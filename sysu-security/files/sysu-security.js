'use strict';
'require view';
'require form';
'require rpc';
'require poll';
'require tools.widgets as widgets';

var callStatus = rpc.declare({
	object: 'sysu-security',
	method: 'status',
	expect: { '': {} },
	reject: true
});

var states = {
	disabled: '已停用',
	stopped: '服务已停止',
	invalid: '配置无效，请检查接口、网关和 MAC',
	waiting: '等待接口和默认网关',
	unsupported: '所选接口不支持以太网邻居绑定',
	gateway_changed: '当前默认网关与配置不符，未绑定',
	protected: '永久邻居项已生效',
	external: '已有相同的永久邻居项，由外部管理',
	conflict: '存在其他组件管理的邻居项，请先处理冲突',
	unbound: '绑定未生效，请查看系统日志',
	error: '无法读取运行状态'
};

var raStates = {
	disabled: '未启用',
	active: '已过滤非可信来源的 RA 和所有 IPv6 Redirect',
	unbound: '入口规则未生效',
	conflict: '防护规则表由外部管理'
};

function addFamily(map, v6) {
	var id = v6 ? 'ndp' : 'arp';
	var section = map.section(form.NamedSection, id, id, v6 ? 'IPv6 网关防护' : 'IPv4 网关防护');
	var enabled = section.option(form.Flag, 'enabled', '启用防护');
	enabled.rmempty = false;

	var network = section.option(widgets.NetworkSelect, 'network', '上联逻辑接口');
	network.nocreate = true;
	var gateway = section.option(form.Value, 'gateway', v6 ? '可信网关链路本地 IPv6' : '可信网关 IPv4');
	gateway.datatype = v6 ? 'ip6addr("nomask")' : 'ip4addr("nomask")';
	if (v6) {
		gateway.description = '填入 fe80::/10 内的网关地址。按所选接口限定范围，地址无需附加 %接口名。';
		gateway.validate = function(sectionId, value) {
			return /^fe[89ab][0-9a-f]:/i.test(value) && !/%/.test(value) ? true : '请输入链路本地 IPv6 地址';
		};
	}

	var mac = section.option(form.Value, 'mac', '可信网关 MAC');
	mac.datatype = 'macaddr';
	mac.description = '请通过网管或独立可信记录核实。下方的邻居缓存仅供排查。';
	mac.validate = function(sectionId, value) {
		return /^[0-9a-f][02468ace](:[0-9a-f]{2}){5}$/i.test(value) &&
			value !== '00:00:00:00:00:00' ? true : '请输入有效的单播 MAC 地址';
	};

	[network, gateway, mac].forEach(function(option) {
		option.depends('enabled', '1');
		option.rmempty = false;
		option.retain = true;
	});
}

function renderStatus(v6) {
	var status = E('strong', { 'aria-live': 'polite' });
	var fields = [
		['生效接口', function(s) { return s.device ? s.network + ' / ' + s.device : s.network; }],
		['当前默认网关', function(s) { return (s.gateways || []).join('、'); }],
		['已配置绑定', function(s) { return [s.gateway, s.mac].filter(Boolean).join(' / '); }],
		['当前邻居项', function(s) { return [s.observed_mac, s.neighbor_state].filter(Boolean).join(' / '); }]
	];
	if (v6) {
		fields.push(['路由器通告防护', function(s) { return raStates[s.ra]; }]);
		fields.push(['同接口的其他 IPv6 默认下一跳', function(s) { return (s.other_gateways || []).join('、'); }]);
	}
	var rows = fields.map(function(field) {
		return E('div', { 'class': 'tr' }, [
			E('div', { 'class': 'td left' }, field[0]),
			E('div', { 'class': 'td left' })
		]);
	});
	return {
		node: E('div', { 'class': 'cbi-section' }, [
			E('h3', {}, v6 ? 'IPv6 运行状态' : 'IPv4 运行状态'),
			E('p', {}, status),
			E('div', { 'class': 'table' }, rows)
		]),
		update: function(s) {
			s = s || {};
			var message = states[s.state] || states.error;
			if (status.textContent !== message)
				status.textContent = message;
			rows.forEach(function(row, i) {
				row.lastChild.textContent = fields[i][1](s) || '—';
			});
		}
	};
}

return view.extend({
	load: function() { return L.resolveDefault(callStatus(), {}); },

	render: function(initial) {
		var map = new form.Map('sysu-security', 'SYSU 安全');
		addFamily(map, false);
		addFamily(map, true);
		var ipv4 = renderStatus(false), ipv6 = renderStatus(true);
		function update(data) {
			ipv4.update(data.ipv4);
			ipv6.update(data.ipv6);
		}

		return map.render().then(function(node) {
			update(initial);
			poll.add(function() { return L.resolveDefault(callStatus(), {}).then(update); }, 5);
			return E('div', {}, [node, ipv4.node, ipv6.node]);
		});
	}
});
