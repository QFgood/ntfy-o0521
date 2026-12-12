# ntfy-o0521（非官方个人修改版 / Unofficial Fork）

> **声明 / Notice**
>
> 本仓库是基于上游开源项目 **[binwiederhier/ntfy](https://github.com/binwiederhier/ntfy)** 的**非官方个人修改版（Unofficial Fork）**，仅用于个人自部署与和 **[dockge-o0521](https://github.com/QFgood/dockge-o0521)** / **[DockDesk](https://github.com/QFgood/dead)** 的通知链路联动，与官方 `ntfy` 项目及作者无任何隶属关系。
>
> This repository is an **unofficial personal fork** of **[binwiederhier/ntfy](https://github.com/binwiederhier/ntfy)** for self-hosting and runtime notification forwarding to Dockge. It is not affiliated with or endorsed by the official ntfy project.
>
> - **上游原项目 / Upstream**: https://github.com/binwiederhier/ntfy
> - **开源许可 / License**: 完整保留上游的 [Apache License 2.0](LICENSE) 与 [GPLv2](LICENSE.GPLv2) 及原作者版权声明。

## 相对上游的核心改动（Apache 2.0 第 4 条说明）

在保留原版 `ntfy` HTTP Pub-Sub 消息推送能力的全部特性基础上，本修改版新增了以下定制功能：

- **Dockge 运行时消息转发**：支持将指定 Topic 的 ntfy 消息实时转发至 `dockge-o0521` 的内置通知中心（支持通过配置项 `DockgeForwardURL`、`DockgeForwardToken`、`DockgeForwardTopics` 指定转发地址、鉴权令牌与监听主题）。
- **免重启热更新转发配置**：新增管理员接口 `/v1/dockge/config`，支持在服务运行期间动态读取与修改转发目标与 Topic，并持久化保存至 `dockge-forward.json`，无需重启容器即可生效。

## 自部署与开发

本仓库沿用上游 Go / Docker 构建方式：

```bash
git clone https://github.com/QFgood/ntfy-o0521.git
cd ntfy-o0521
go test ./server/...
```

## 上游文档与官方资源

原版 `ntfy` 的完整使用文档、官方托管服务（`ntfy.sh`）以及官方移动端 App 请访问上游仓库 **[binwiederhier/ntfy](https://github.com/binwiederhier/ntfy)** 与 **[ntfy.sh/docs](https://ntfy.sh/docs/)**。
