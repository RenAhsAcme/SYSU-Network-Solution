#!/usr/bin/ruby
require 'yaml'

speculate, routing, *servers = ARGV
campus = servers.grep(/\A\d{1,3}(\.\d{1,3}){3}\z/).select { |s| s.split('.').all? { |n| n.to_i < 256 } }.uniq
abort 'WAN has no IPv4 DNS server' if campus.empty?
def forward(tag, addresses, options = {})
  { 'tag' => tag, 'type' => 'forward', 'args' => options.merge(
    'concurrent' => [addresses.size, 2].min, 'upstreams' => addresses.map { |s| { 'addr' => s } }) }
end
plugins = [
  forward('campus', campus),
  forward('domestic', %w[https://223.5.5.5/dns-query https://223.6.6.6/dns-query]),
  forward('overseas', %w[https://8.8.8.8/dns-query https://1.1.1.1/dns-query], 'socks5' => '127.0.0.1:6054'),
  { 'tag' => 'policy', 'type' => 'sysu_policy', 'args' => {
    'rules' => '/usr/share/sysu-dns/rules', 'speculate' => speculate == '1', 'routing' => routing == '1' } }
]
%w[udp tcp].each do |transport|
  plugins << { 'type' => "#{transport}_server", 'args' => { 'listen' => '127.0.0.1:6053', 'entry' => 'policy' } }
end
puts YAML.dump('plugins' => plugins, 'api' => { 'http' => '127.0.0.1:6057' })
