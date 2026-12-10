"""Build MosDNS rules from the supplied template and a pinned MetaCubeX snapshot."""
import argparse
import ipaddress
from pathlib import Path
import re
from urllib.request import urlopen

ROOT = Path(__file__).resolve().parent
REV = "8461da715c5570fd691cd5467cc3b19718ff2cae"


def geosite(tag, revision):
    url = f"https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/{revision}/geo/geosite/{tag}.list"
    with urlopen(url, timeout=60) as response:
        for line in response.read().decode().splitlines():
            if line.startswith("+."):
                yield "domain:" + line[2:]
            elif re.fullmatch(r"[\w.-]+", line):
                yield "full:" + line
            elif line:
                raise ValueError(f"Unsupported geosite entry in {tag}: {line}")


def template_rules(path):
    types = {"DOMAIN": "full", "DOMAIN-SUFFIX": "domain", "DOMAIN-KEYWORD": "keyword"}
    for kind, name, target in re.findall(r"^\s*- '(DOMAIN[^,]*),([^,]+),([^']+)'\s*$", path.read_text(encoding="utf8"), re.M):
        if kind in types and "拦截" not in target:
            group = "domestic" if "直连" in target or "国内媒体" in target else "overseas"
            yield f"{group} {types[kind]}:{name.lower()}"


def build(out, revision, template):
    peers = set()
    for line in (ROOT / "somepeers6.txt").read_bytes().splitlines():
        fields = line.split()
        if fields and b":" in fields[0]:
            peers.add(str(ipaddress.IPv6Network(fields[0].decode(), strict=False)))
    company = set()
    for tag in ("tencent", "sohu", "netease", "sina", "bytedance"):
        company.update(geosite(tag, revision))
    domestic = set(geosite("cn", revision))
    foreign = set()
    rows = template_rules(template) if template else (ROOT / "template-domains.txt").read_text().splitlines()
    for row in rows:
        group, rule = row.split(" ", 1)
        (domestic if group == "domestic" else foreign).add(rule)
    out.mkdir(parents=True, exist_ok=True)
    for name, values in [("peers6", peers), ("company", company), ("domestic", domestic), ("overseas", foreign)]:
        if not values:
            raise ValueError(f"Empty rules: {name}")
        (out / name).write_text("\n".join(sorted(values)) + "\n", encoding="utf8", newline="\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--revision", default=REV)
    parser.add_argument("--template", type=Path, help="Import domain rules from a local Clash YAML reference")
    args = parser.parse_args()
    build(args.output, args.revision, args.template)
