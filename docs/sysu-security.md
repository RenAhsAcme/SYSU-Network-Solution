# SYSU 安全

**SYSU 安全**是独立的 OpenWrt 软件包 `sysu-security`，LuCI 入口在 **服务 → SYSU 安全**。IPv4 和 IPv6 可以各自选择一个逻辑上联，并分别启用防护。

## 构建与启用

将仓库的 `sysu-security` 目录链接到目标 OpenWrt SDK 的 `package/sysu-security`。更新并安装 SDK feeds 后运行 `make menuconfig`，在 **Network → SYSU Security with LuCI** 中选为模块，再运行 `make package/sysu-security/compile V=s`。软件包使用该 SDK 支持的格式。

安装后两项防护默认关闭。在 LuCI 选择上联逻辑接口，填入由网管或独立可信记录确认的网关地址和单播 MAC，再启用并保存应用。常见的接口是 `wan` 和 `wan6`，可以映射到同一物理设备。IPv6 配置填写 `fe80::/10` 内的链路本地地址，省略 `%接口名`。填错 MAC 或 IPv6 网关会影响对应协议的网络访问，启用前请保留 LAN 管理通道。

## 防护与状态

- **IPv4 ARP**。当指定地址仍是 netifd 和内核各自记录的默认下一跳时，安装 `PERMANENT` 邻居项。DHCP、静态上联和 VLAN 都可以使用；逻辑接口的实际三层设备由 netifd 解析。
- **IPv6 邻居发现与路由器通告**。对符合相同条件的链路本地网关安装 NDP 永久项，支持 OpenWrt 的按源前缀默认路由。所选设备可用时，在其入口只允许来自可信 IPv6 和 MAC 对的路由器通告，并丢弃该入口的 IPv6 Redirect。过滤先于 odhcp6c 和 odhcpd 的 RA 处理，也适用于 IPv6 RA 中继。正常的邻居请求、其他目标的邻居通告、DHCPv6 和路径 MTU 探测仍按原来的路径处理。

接口、网关或配置变化会触发同步。停用时只撤回插件自建的邻居项和 RA 规则。已有的外部永久项会显示在 LuCI。若从手工脚本迁移，在受控窗口停用旧脚本并清理其永久项，再启用插件。

状态页单独显示 IPv6 RA 规则和同接口的其他 IPv6 默认下一跳。启用过滤前已被系统接受的路由会按原生命周期处理。防护覆盖选定的本地上联。共享二层网络中真实 MAC 被复制、上游回程表受污染，以及多台合法路由器需要同时发布 RA 的场景，需要网络侧配合。

可以用 `ubus call sysu-security status` 查看详细状态，或用 `logread -e sysu-security` 检查同步错误。
