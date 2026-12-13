> [!TIP]
>
> 该仓库的相关文档撰写仍处于施工阶段。你看到的文档可能不完整。
>
> 本仓库为 OpenWrt 提供了覆盖认证、SNAT、安全、DNS 优化四个插件，可利用 AI 工具阅读以快速部署到你的设备上。

> [!WARNING]
>
> 该仓库的初衷是互帮互助，总结前辈经验，帮助同学加速基础设施配置工作。该仓库绝对不会为黑灰产、严重影响师生用网公平、干扰中大网络基础设施的行为提供任何便利！
>
> 我们坚决反对利用本仓库提供情报的衍生信息，针对性地从事危害公平绿色网络环境的行为，包括但不限于大量占用闲置带宽，不合理使用校园网，实施网络攻击等。
>
> 如果您执意从事上述行为，我们为您准备了其他焚诀，[请点击阅读](https://www.baidu.com/s?wd=%E5%85%A8%E5%AE%B6%E6%AD%BB%E5%AE%8C%E6%80%8E%E4%B9%88%E5%8A%9E)。
>
> The original intent of this repository is to foster mutual assistance—pooling the experience of those who came before us to help fellow students expedite the setup of their network infrastructure. This repository will, under no circumstances, facilitate illicit or "gray-area" activities, nor will it support actions that compromise equitable network access for students and faculty or interfere with the university’s network infrastructure.
>
> We strictly oppose the use of any information derived from this repository to engage in activities that undermine a fair and healthy network environment. Such prohibited actions include, but are not limited to, the excessive consumption of idle bandwidth, the unreasonable use of the campus network, or the execution of cyberattacks.
>
> Should you persist in such behavior, we have prepared a special "remedy" for you—[click here to read it](https://www.google.com/search?q=What+should+I+do+if+my+entire+family+dies).

# 中山大学校园网 - 适用于学生的畅享方案

作为学生畅游校园网的方案。

## 背景

如果你是一名热爱技术、喜欢折腾的同学，你一定已经发现校园网在某些方面无法满足你的需求。例如：802.11x 的无线网无法为笨终端提供服务，不知道如何组建一个可以由自己自由使用的内网，又或者另外一些不能明说的问题。

这个仓库将以一名新生的角度出发，帮助你组建一个属于你的网络体验，同时将你引入~~计算机网络运维这样的歧途上~~探索计算机网络基础与运维的路途上。

## 如何开始

我们假设你已具有一定的计算机基础。请将本仓库克隆至本地阅读。

如果你想为你的宿舍打造良好的用网体验，请参阅 [../docs/openwrt.md](../docs/openwrt.md)；

如果你想为你日常连接 SYSU-SECURE 进行调优，请参阅 [../docs/secure.md](../docs/secure.md)；

如果你想了解校园网的各种情报，请参阅 [../docs/intelligence.md](../docs/intelligence.md)；

如果你想了解为什么相关方案被毙掉，或其他相关说明，请参阅 [../docs/troubleshooting.md](../docs/troubleshooting.md)；

## 如何贡献

欢迎您通过 Issue 和 PR 更新本仓库。详细请见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可

本仓库代码文件使用 [GPL-v3](../LICENSE) 许可，对于拥有单独许可证且不与 GPL-v3 兼容的部分，遵循它们各自的许可证。

本仓库文档部分采用 [CC BY-NC 4.0](../LICENSE-CC) 许可，请使用 GitHub SYSU 组织署名，如果允许，按照 GitHub 贡献者页面排行顺序署名所有贡献者。

## 致谢

本仓库最初整体来源于 [RenAhsAcme/SYSU-Network-Solution](https://github.com/RenAhsAcme/SYSU-Network-Solution)；

MiniEAP 来源于 []()，其中提供中山大学校园网认证补丁的是 [KumaTea](https://github.com/KumaTea)。

## 其他声明

- 受限于各校区网络架构差异，本仓库提到的很多内容无法在【广州校区北校园】使用。如果您是位于北校的技术爱好者，我们希望您能贡献维护北校专题，感谢！
