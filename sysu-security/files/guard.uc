import * as fs from 'fs';
import { cursor } from 'uci';
import { AF_INET6, sockaddr } from 'socket';
import { connect, error as ubus_error } from 'ubus';

const RUN = '/var/run/sysu-security/';
const ACTIVE = RUN + 'active';
const CONFIG = '/etc/config/sysu-security';
const IP = '/usr/libexec/ip-full';
const NFT = '/usr/sbin/nft';
const PROTOCOL = '173';
const TABLE = 'sysu_security';
const TABLE_OWNER = 'SYSU Security IPv6';
const families = {
	ipv4: { flag: '-4', section: 'arp', network: 'wan', owner: RUN + 'neighbor.json' },
	ipv6: { flag: '-6', section: 'ndp', network: 'wan6', owner: RUN + 'neighbor6.json' }
};

function valid_network(name) {
	return type(name) == 'string' && match(name, /^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}$/);
}

function valid_device(name) {
	return type(name) == 'string' && name != '.' && name != '..' &&
		match(name, /^[a-zA-Z0-9_.:-]{1,15}$/);
}

function normalize_gateway(family, addr) {
	if (type(addr) != 'string') return null;
	if (family.flag == '-6') {
		if (!match(addr, /^[0-9a-fA-F:]{2,39}$/)) return null;
		let parsed = sockaddr(addr);
		return parsed?.family == AF_INET6 && match(parsed.address, /^fe[89ab][0-9a-f]:/) ?
			parsed.address : null;
	}
	if (!match(addr, /^(0|[1-9][0-9]{0,2})(\.(0|[1-9][0-9]{0,2})){3}$/)) return null;
	let octets = map(split(addr, '.'), n => +n);
	if (octets[0] > 0 && octets[0] < 224 && octets[0] != 127 &&
		length(filter(octets, n => n > 255)) == 0) return addr;
	return null;
}

function valid_mac(mac) {
	return type(mac) == 'string' && mac != '00:00:00:00:00:00' &&
		match(mac, /^[0-9a-f][02468ace](:[0-9a-f]{2}){5}$/);
}

function run(args) {
	let command = join(' ', map(args, s => "'" + replace(s, /'/g, "'\\''") + "'"));
	let proc = fs.popen('exec ' + command + ' 2>/dev/null');
	if (!proc) die(args[0] + ' unavailable');
	let output = proc.read('all') || '';
	return { output, ok: proc.close() === 0 };
}

function command_json(args) {
	let result = run(args);
	if (!result.ok) die(join(' ', args) + ' failed');
	return json(result.output);
}

function ip_json(args) {
	let data = command_json([IP, '-j', ...args]);
	if (type(data) != 'array') die('invalid ip output');
	return data;
}

function ifindex(dev) {
	return +(fs.readfile('/sys/class/net/' + dev + '/ifindex', 32) || 0);
}

function neighbor(family, dev, gateway) {
	return ip_json(['-N', family.flag, 'neigh', 'show', 'to', gateway, 'dev', dev, 'nud', 'all'])[0];
}

function has_state(entry, state) {
	return index(entry?.state || [], state) >= 0;
}

function ours(entry, record) {
	return has_state(entry, 'PERMANENT') && entry.lladdr == record.mac &&
		'' + entry.protocol == PROTOCOL;
}

function same(a, b) {
	return a && b && a.dev == b.dev && a.ifindex == b.ifindex && a.gateway == b.gateway && a.mac == b.mac;
}

function owner(family) {
	if (!fs.stat(family.owner)) return null;
	let record = json(fs.readfile(family.owner, 1024) || '');
	if (!valid_device(record?.dev) || type(record.ifindex) != 'int' || record.ifindex < 1 ||
		!normalize_gateway(family, record.gateway) || !valid_mac(record.mac))
		die('invalid neighbor ownership record');
	return record;
}

function remove(path) {
	if (fs.stat(path) && !fs.unlink(path)) die('cannot remove ' + path);
}

function release(family, record) {
	if (!record) return;
	let dev = record.dev;
	if (ifindex(dev) != record.ifindex) {
		// 同一设备改名后，内核邻居项仍跟随原 ifindex。
		dev = filter(ip_json(['link', 'show']), link => link.ifindex == record.ifindex)[0]?.ifname;
	}
	if (valid_device(dev) && ours(neighbor(family, dev, record.gateway), record)) {
		let args = [IP, family.flag, 'neigh', 'del', record.gateway, 'dev', dev];
		if (!run(args).ok && ifindex(dev) == record.ifindex &&
			ours(neighbor(family, dev, record.gateway), record)) die('cannot release neighbor');
	}
	remove(family.owner);
}

function inspect(family, cfg) {
	let v6 = family.flag == '-6';
	let gateway = normalize_gateway(family, cfg.gateway);
	let mac = type(cfg.mac) == 'string' ? lc(cfg.mac) : '';
	let state = 'waiting';
	if (cfg.enabled == '0') state = 'disabled';
	else if (cfg.enabled != '1' || !valid_network(cfg.network) || !gateway || !valid_mac(mac)) state = 'invalid';
	else if (!fs.stat(ACTIVE)) state = 'stopped';
	let view = { state, network: cfg.network || '', gateway: gateway || cfg.gateway || '', mac, gateways: [] };
	if (!valid_network(cfg.network)) return { view };

	let bus = connect(null, 2);
	if (!bus) die('ubus unavailable');
	let iface = bus.call('network.interface.' + cfg.network, 'status');
	if (!iface && ubus_error(true) != 4) die('netifd status unavailable');
	let dev = iface?.l3_device;
	if (!iface?.up || !valid_device(dev)) return { view };
	view.device = dev;

	let link = ip_json(['link', 'show', 'dev', dev])[0];
	if (link?.link_type != 'ether' || index(link.flags || [], 'NOARP') >= 0) {
		if (state == 'waiting') view.state = 'unsupported';
		return { view };
	}

	let desired = state == 'waiting' ? { dev, ifindex: link.ifindex, gateway, mac } : null;
	let ra = v6 ? desired : null;
	// 过滤 RA 无须等待默认路由；固定邻居仍须同时核对 netifd 与内核。
	let routes = ip_json([family.flag, 'route', 'show', 'table', 'all', 'default', 'dev', dev]);
	let visible = [];
	for (let route in routes) {
		for (let next in (route.nexthops || [route])) {
			let addr = type(next.gateway) == 'string' ? lc(next.gateway) : null;
			if (addr && (!next.dev || next.dev == dev) && index(visible, addr) < 0) push(visible, addr);
		}
	}
	let zero = v6 ? '::' : '0.0.0.0';
	for (let route in iface.route || []) {
		let addr = normalize_gateway(family, route.nexthop);
		if (route.target == zero && route.mask == 0 && addr && index(view.gateways, addr) < 0 &&
			length(filter(routes, r => r.gateway == addr))) push(view.gateways, addr);
	}
	if (v6) view.other_gateways = filter(visible, addr => addr != gateway);
	if (index(view.gateways, gateway) < 0) {
		if (state == 'waiting' && length(visible)) view.state = 'gateway_changed';
		return { view, ra };
	}

	let entry = neighbor(family, dev, gateway);
	view.observed_mac = entry?.lladdr || '';
	view.neighbor_state = join(', ', entry?.state || []);
	return { view, entry, target: desired, ra };
}

function binding_state(entry, target, record) {
	if (same(target, record) && ours(entry, record)) return 'protected';
	if (has_state(entry, 'PERMANENT') && entry.lladdr == target.mac) return 'external';
	if (has_state(entry, 'PERMANENT') || has_state(entry, 'NOARP') ||
		'extern_learn' in (entry || {}) || 'extern_valid' in (entry || {})) return 'conflict';
	return 'unbound';
}

function reconcile(family, target, entry, record) {
	if (record && !same(target, record)) {
		release(family, record);
		record = null;
		if (target) entry = neighbor(family, target.dev, target.gateway);
	}
	if (!target || binding_state(entry, target, record) != 'unbound') return;
	if (ifindex(target.dev) != target.ifindex) die('network device changed');

	// 先记录所有权意图，进程中断后也能识别已写入的内核项。
	if (!fs.writefile(family.owner + '.next', sprintf('%J\n', target)) ||
		!fs.rename(family.owner + '.next', family.owner)) die('cannot record neighbor ownership');
	let args = [IP, family.flag, 'neigh', entry ? 'replace' : 'add', target.gateway, 'dev', target.dev,
		'lladdr', target.mac, 'nud', 'permanent', 'protocol', PROTOCOL];
	if (family.flag == '-6') push(args, 'router');
	if (!run(args).ok || !ours(neighbor(family, target.dev, target.gateway), target))
		die('cannot pin gateway neighbor');
}

function ra_rules(target) {
	const ra = ['icmpv6', 'type', '==', 'nd-router-advert'];
	return [
		[ra, ['ip6', 'saddr', '!=', target.gateway]],
		[ra, ['ether', 'saddr', '!=', target.mac]],
		[['icmpv6', 'type', '==', 'nd-redirect']]
	];
}

function ra_status(target) {
	let tables = command_json([NFT, '-j', 'list', 'tables']).nftables;
	if (!length(filter(tables, item => item.table?.family == 'inet' && item.table.name == TABLE)))
		return { state: target ? 'unbound' : 'disabled' };

	let items = command_json([NFT, '-j', 'list', 'table', 'inet', TABLE]).nftables;
	let table = filter(items, item => item.table)[0]?.table;
	if (table?.comment != TABLE_OWNER) return { state: 'conflict' };
	if (!target) return { owned: true, state: 'disabled' };
	let chain = filter(items, item => item.chain)[0]?.chain;
	let rules = map(filter(items, item => item.rule?.chain == 'wan'), item => item.rule.expr);
	let expected = ra_rules(target);
	let active = chain?.name == 'wan' && chain.dev == target.dev && chain.hook == 'ingress' &&
		chain.prio == -300 && chain.policy == 'accept' && length(rules) == length(expected);
	if (active) {
		for (let i = 0; i < length(rules); i++) {
			let expr = rules[i], checks = expected[i];
			if (length(expr) != length(checks) + 2 || !('counter' in expr[-2]) || !('drop' in expr[-1])) {
				active = false;
				break;
			}
			for (let j = 0; j < length(checks); j++) {
				let term = checks[j], test = expr[j]?.match;
				if (test?.left?.payload?.protocol != term[0] || test.left.payload.field != term[1] ||
					test.op != term[2] || test.right != term[3]) active = false;
			}
		}
	}
	return { owned: true, state: active ? 'active' : 'unbound' };
}

function sync_ra(target) {
	let current = ra_status(target);
	if (target && current.state == 'conflict') die('nftables table is managed externally');
	if (current.state == 'active' || (!target && !current.owned)) return;
	let script = current.owned ? 'delete table inet ' + TABLE + '\n' : '';
	if (target) {
		if (ifindex(target.dev) != target.ifindex) die('network device changed');
		script += 'table inet ' + TABLE + ' {\n comment "' + TABLE_OWNER + '"\n chain wan {\n';
		script += sprintf('  type filter hook ingress device "%s" priority -300; policy accept;\n', target.dev);
		for (let rule in ra_rules(target))
			script += '  ' + join(' ', map(rule, term => join(' ', term))) + ' counter drop\n';
		script += ' }\n}\n';
	}
	let path = RUN + 'ra.nft';
	if (!fs.writefile(path, script) || !run([NFT, '-f', path]).ok) die('cannot apply IPv6 RA guard');
}

function update_family(family, cfg, action) {
	let record = owner(family), v6 = family.flag == '-6';
	let stopping = action == 'stop' || (action != 'status' && (cfg.enabled != '1' || !fs.stat(ACTIVE)));
	let current = stopping ? {} : inspect(family, cfg);
	if (action == 'status') {
		if (current.target)
			current.view.state = binding_state(current.entry, current.target, record);
		if (v6) current.view.ra = ra_status(current.ra).state;
		return current.view;
	}

	let ra_error;
	if (v6) {
		try { sync_ra(current.ra); } catch (e) { ra_error = e.message; }
	}
	reconcile(family, current.target, current.entry, record);
	if (ra_error) die(ra_error);
	if (current.view?.state == 'invalid') die('invalid gateway guard settings');
}

let action = ARGV[0];
if (index(['start', 'stop', 'sync', 'status'], action) < 0) die('invalid action');
let config = cursor();
if (action != 'stop' && !config.load(CONFIG)) die('cannot load sysu-security configuration');
if (action == 'start' && !fs.writefile(ACTIVE, '1\n')) die('cannot start service');
if (action == 'stop') remove(ACTIVE);
let statuses = {}, failed = false;
for (let name, family in families) {
	let cfg = action == 'stop' ? {} : config.get_all('sysu-security', family.section);
	if (!cfg) cfg = { enabled: '0', network: family.network };
	if (action == 'sync' && ARGV[1] && ARGV[1] != cfg.network) continue;
	try {
		statuses[name] = update_family(family, cfg, action);
	} catch (e) {
		statuses[name] = { state: 'error' };
		if (action != 'status') warn(name + ': ' + e.message + '\n');
		failed = true;
	}
}
if (action == 'status') printf('%J\n', { ...statuses.ipv4, ...statuses });
else if (failed) exit(1);
