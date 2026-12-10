'use strict';
'require form';
'require rpc';
'require view';

const service = rpc.declare({ object: 'service', method: 'list', params: ['name'], expect: { '': {} } });

return view.extend({
	load() { return service('sysu-dns'); },
	render(data) {
		const instances = data['sysu-dns']?.instances || {};
		const running = Object.values(instances).some(instance => instance.running);
		const m = new form.Map('sysu-dns', 'SYSU DNS', running ? '服务运行中 · 127.0.0.1:6053' : '服务已停止');
		const s = m.section(form.NamedSection, 'main', 'service');
		s.option(form.Flag, 'enabled', '启用服务').rmempty = false;
		s.option(form.Flag, 'speculate', '并行预查询备用 DoH').rmempty = false;
		s.option(form.Flag, 'routing', '启用 OpenClash 分流', '按安装说明接入 OpenClash 后启用。').rmempty = false;
		const group = s.option(form.Value, 'group', '代理策略组', '留空时选择仅包含代理节点的自动测速组。更改后需重新生成 OpenClash 配置。');
		group.depends('routing', '1');
		return m.render();
	}
});
