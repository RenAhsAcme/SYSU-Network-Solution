#!/usr/bin/ruby
require 'yaml'

path, requested = ARGV
cfg = YAML.load_file(path, aliases: true)
groups = cfg.fetch('proxy-groups')
nodes = Array(cfg['proxies']).to_h { |node| [node['name'], node['type']] }
by_name = groups.to_h { |g| [g['name'], g] }
def proxy_only?(name, groups, nodes, parents = [])
  return false if %w[DIRECT GLOBAL PASS COMPATIBLE].include?(name) || parents.include?(name)
  g = groups[name]
  return nodes.key?(name) && !%w[direct dns].include?(nodes[name]) unless g
  choices = Array(g['proxies'])
  return false unless Array(g['use']).empty?
  return false if %w[include-all include-all-providers include-all-proxies].any? { |k| g[k] }
  !choices.empty? && choices.all? { |n| proxy_only?(n, groups, nodes, parents + [name]) }
end
group = requested unless requested.to_s.empty?
group ||= groups.find { |g| g['type'] == 'url-test' && proxy_only?(g['name'], by_name, nodes) }&.fetch('name')
abort 'Select a proxy-only group in SYSU DNS' unless group && proxy_only?(group, by_name, nodes)

dns = cfg['dns'] ||= {}
dns.merge!('enable' => true, 'ipv6' => true, 'enhanced-mode' => 'redir-host',
           'nameserver' => ['127.0.0.1:6053'], 'proxy-server-nameserver' =>
           %w[https://223.5.5.5/dns-query#DIRECT&disable-ipv6=true https://223.6.6.6/dns-query#DIRECT&disable-ipv6=true])
%w[fallback fallback-filter nameserver-policy direct-nameserver proxy-server-nameserver-policy].each { |k| dns.delete(k) }
cfg['ipv6'] = true
Array(cfg['proxies']).each { |node| node['ip-version'] = 'ipv4' }
(cfg['proxy-providers'] || {}).each_value do |provider|
  (provider['override'] ||= {})['ip-version'] = 'ipv4'
end
listeners = cfg['listeners'] ||= []
[['sysu-doh', 'socks', 6054], ['sysu-tcp', 'redir', 6055], ['sysu-udp', 'tproxy', 6056]].each do |name, type, port|
  listeners.reject! { |l| l['name'] == name }
  abort "Mihomo port conflict: #{port}" if listeners.any? { |l| l['port'].to_s == port.to_s }
  listener = { 'name' => name, 'type' => type, 'port' => port,
               'listen' => type == 'redir' ? '0.0.0.0' : '127.0.0.1', 'proxy' => group, 'udp' => type == 'tproxy' }
  # OpenClash 的全局 authentication 也施加于 SOCKS 入站；显式空 users 使本机专用入口免认证，mosdns 不支持 SOCKS5 认证。
  listener['users'] = [] if type == 'socks'
  listeners << listener
end
puts YAML.dump(cfg)
