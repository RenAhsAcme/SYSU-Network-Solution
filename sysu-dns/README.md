# SYSU DNS

SYSU DNS 是面向 OpenWrt 25.12 x86-64、firewall4 和 OpenClash Redir-Host 的 MosDNS v5 定制包。dnsmasq 继续服务 LAN，Mihomo 将 DNS 转给本机的 SYSU DNS。软件包默认关闭。

## 安装与接入

1. 在路由器安装本地构建的软件包。当前构建产物未签名。

   ```sh
   apk add --allow-untrusted ./sysu-dns-0.1.0-r1-x86_64.apk
   ```

2. 在 OpenClash 的两个自定义脚本中，各将下列对应调用放在已有配置操作之后、最后一个 `exit 0` 之前。保留文件原有内容。两处调用在后续配置重建和防火墙重建时继续生效。

   | 文件 | 加入的命令 |
   | --- | --- |
   | `/etc/openclash/custom/openclash_custom_overwrite.sh` | `[ ! -x /usr/share/sysu-dns/overwrite ] || /usr/share/sysu-dns/overwrite "$1" || exit 1` |
   | `/etc/openclash/custom/openclash_custom_firewall_rules.sh` | `[ ! -x /usr/share/sysu-dns/firewall ] || /usr/share/sysu-dns/firewall || exit 1` |

3. 在 LuCI 的「服务 → SYSU DNS」启用服务及 OpenClash 分流，保存并应用。代理策略组可填写现有具体节点或成员固定、全部通往代理的组。留空会选择首个符合条件的 url-test 组。订阅更新后会重新检查。包含 DIRECT、动态 provider 成员或 include-all 的组不能用作此入口。
4. 确认 SYSU DNS 已监听，再使 OpenClash 重新生成配置并重启。此步会影响当前代理连接。原有 dnsmasq → Mihomo 转发应已正常工作，OpenClash 需启用 UDP 代理及对应的 IPv6 接管。请保留管理端到路由器的本地访问。

   ```sh
   nslookup -type=aaaa www.edu.cn 127.0.0.1:6053
   /etc/init.d/openclash restart
   nslookup -type=a example.org 127.0.0.1
   ```

只启用「服务」可单独测试校园和国内上游。境外 DoH 需要专用的 Mihomo SOCKS5 入口。停用时先取消「OpenClash 分流」，保留 SYSU DNS 服务在线，重新生成 OpenClash 配置，确认原 DNS 链路可用后再停止或卸载 SYSU DNS。卸载后可以移除上述两行。

## 查询与分流

校园 DNS 从 WAN 获取 IPv4 地址。A 和 AAAA 并行探测，一个域名的并发请求共享同一轮结果。策略按表中顺序判定。

| 命中条件 | 返回 A 的来源 | 返回 AAAA | 业务出站 |
| --- | --- | --- | --- |
| 校园 AAAA 中至少一个地址命中亲和前缀 | 校园 DNS | 命中前缀的地址 | 直连 |
| 腾讯、搜狐、网易、新浪、字节跳动域名 | 校园 DNS | NODATA | 直连 |
| 其他国内域名 | 阿里 IPv4 DoH | NODATA | 直连 |
| 其他境外域名 | 经专用 SOCKS5 的 Google 或 Cloudflare DoH | NODATA | 配置的代理 |

表中的 NODATA 对应域名存在的情形。最终上游返回 NXDOMAIN 时保留该状态。校园 AAAA 探测失败返回 SERVFAIL，下次请求重新探测。可以关闭推测式 DoH 查询。指定企业始终只探测校园 DNS。

MosDNS 提供监听、上游传输、连接复用、域名和 IP 匹配、缓存容器及指标。插件按联合决策的最短有效 TTL 缓存，最多五分钟。HTTPS/SVCB 保留 ALPN、端口等参数，移除地址提示，若提示属于必需参数则舍弃该条记录。策略会修改签名覆盖的记录，要求端到端 DNSSEC 验证的客户端可能拒绝过滤后的应答。[MosDNS v5](https://github.com/IrineSistiana/mosdns)

完整分流模式在 DNS 应答前将选中的地址写入带超时的 nftables 集合。OpenClash 的直连例外位于地区分流之前，境外 IPv4 通过专用 redir/tproxy 入站绑定同一代理。本机 SOCKS5 端口是 6054，TCP 重定向端口是 6055，UDP 透明代理端口是 6056。本机 SOCKS5 入口显式配置空 `users`，因此不受 OpenClash 的 SOCKS5/HTTP(S) 代理认证影响。节点使用独立的国内 DoH 和 IPv4 建连。软件包使用目标环境已有的 OpenClash 策略路由标记 `0x162` 和 fw4 链；其他 TUN、iptables 或自定义标记布局需要适配。[Mihomo 入站配置](https://wiki.metacubex.one/en/config/inbound/listeners/)

这些地址规则优先于普通 Mihomo 域名规则。依赖其广告拒绝、应用分组或特定域名覆盖的用户应在切换前核对效果。启用覆盖后，原 Mihomo nameserver-policy 和 fallback 由联合决策接管；需要保留的私有域名解析应在 dnsmasq 设置专用上游。Redir-Host 下多个域名可能共享同一 IP，同时命中时直连优先。客户端自带的外部 DoH 或超期缓存无法与路由器同步。IPv4 代理例外跳过 OpenClash 本地保留地址集。

## 运行与规则维护

- `logread -e sysu-dns` 查看启动和上游错误。通过 `curl -s http://127.0.0.1:6057/metrics` 查看 `mosdns_sysu_dns_decisions_total` 和 MosDNS 上游指标。
- `nft list set inet fw4 sysu_direct4`、`sysu_direct6` 和 `sysu_proxy4` 可核对决策及剩余时间。OpenClash 防火墙钩子会从在途服务的有效缓存恢复集合。
- `somepeers6.txt` 提供亲和前缀。`template-domains.txt` 仅包含参考模板的域名分类。`rules.py` 将这些规则与固定提交的 MetaCubeX 国内域名及五家企业的 geosite 快照合并。原始订阅配置不随包分发。更新规则可替换前缀文件、更新脚本内的快照提交并重新构建。也可用 `python3 rules.py 新目录 --revision 提交号 --template 本地参考.yaml` 生成新规则，检查后整套替换 `/usr/share/sysu-dns/rules` 并重启服务。[MetaCubeX 规则快照](https://github.com/MetaCubeX/meta-rules-dat/tree/8461da715c5570fd691cd5467cc3b19718ff2cae/geo/geosite)

## 构建和验证

在 Linux 上准备 Go 1.24.9 或以上版本、Python 3 和包含 host apk/fakeroot 的 OpenWrt 25.12 构建树。在本目录执行：

```sh
go test ./...
SDK=/path/to/openwrt sh build.sh
```

产物位于仓库的 `dist/sysu-dns/`。构建脚本也可通过 `BINARY` 和 `RULES` 使用预先交叉编译的 Linux amd64 二进制及生成好的规则目录。源码采用仓库 GPL-3.0 许可证。

`router_test.go` 提供真机采样。将 Linux amd64 测试二进制复制到路由器，用 `SYSU_DNS_TEST_ADDR=127.0.0.1:6053 ./router-test -test.run TestRouter -test.v` 测量四个域名的首次查询和各 100 次交替 A/AAAA 查询，并检查 TCP 监听。首次查询耗时取决于各层缓存及当前出口。
