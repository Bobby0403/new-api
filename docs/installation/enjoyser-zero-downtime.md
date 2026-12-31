# 享优 AI（Enjoyser）New API 零断线（蓝绿双槽）部署与运维指南

本指南适用于新加坡生产节点（`enjoyser-sg`、`https://api.enjoyser.net`）的 `ghcr.io/bobby0403/new-api` 零断线发布与秒级回滚。

---

## 1. 为什么 `new-api` 天然适合单机蓝绿零断线

1. **内置优雅排水（无需修改 `Dockerfile`）**：`Dockerfile` 已使用 exec 形态 `ENTRYPOINT ["/new-api"]`，`SIGTERM` 直达 Go 主进程，`main.go` 已原生执行 `srv.Shutdown(ctx)`，默认等待在途 LLM 流式响应 / 生图请求自然结束最长 `SHUTDOWN_TIMEOUT_SECONDS=120` 秒，再优雅退出。
2. **多实例无状态共享**：`new-api` 共享同机 `1panel-postgresql` 与 `1panel-redis`，官方原生支持多容器短暂共存，不会产生计费、渠道状态或限流冲突。
3. **OpenResty 原生无损重载**：通过将新加坡 `1panel-openresty` 站点代理指向单独的 `new-api-upstream.inc` 文件并执行 `openresty -s reload`，新流量 0ms 切入新槽，老 OpenResty worker 继续把旧槽上在途的流式对话/生图请求服务完再退出。

---

## 2. 蓝绿双槽配置

本仓库配套的蓝绿 Compose 模板位于 [deploy/docker-compose.bluegreen.yml](../../deploy/docker-compose.bluegreen.yml)：

- 蓝槽：`new-api-blue`（监听 `127.0.0.1:3001 -> 3000`）
- 绿槽：`new-api-green`（监听 `127.0.0.1:3002 -> 3000`）
- 环境变量：`SHUTDOWN_TIMEOUT_SECONDS=120`，Docker `stop_grace_period: 135s`（略大于进程优雅退出超时，确保不会在排空前被 `SIGKILL`）。

---

## 3. 首次初始化步骤（一次性，且迁移过程本身 0 断线）

> **核心原则**：首次从原单容器（`127.0.0.1:3000`）切到蓝绿双槽时，**不要先停旧 `new-api` 容器**。

1. **上传蓝绿 Compose 模板到新加坡节点**（确认 `/opt/deploy/new-api/app.env` 已包含原 1Panel Compose 内的所有环境变量，切勿把密钥提交到仓库）：
   ```bash
   scp deploy/docker-compose.bluegreen.yml enjoyser-sg:/opt/1panel/docker/compose/new-api/docker-compose.bluegreen.yml
   ```
2. **改造新加坡 `1panel-openresty` 反代配置**：
   - 将 `/opt/1panel/www/sites/api.enjoyser.net/proxy/root.conf` 中的固定一行：
     ```nginx
     proxy_pass http://127.0.0.1:3000;
     ```
     替换为（容器内挂载路径为 `/www/sites/...`，对应宿主机 `/opt/1panel/www/sites/...`）：
     ```nginx
     include /www/sites/api.enjoyser.net/proxy/new-api-upstream.inc;
     ```
   - **同机 Worker 内网入口（统一走网关，不直连容器）**：将 [deploy/openresty-new-api-internal.conf](../../deploy/openresty-new-api-internal.conf) 上传至 `/opt/1panel/www/conf.d/new-api-internal.conf`（仅监听 `127.0.0.1:13000` 与 Docker 宿主机私网网桥 IP，复用同一份 `include /www/sites/api.enjoyser.net/proxy/new-api-upstream.inc;`），并把 `runtime-worker-oc` 的 `NEW_API_BASE_URL` 配成 `http://host.docker.internal:13000`。这样内网和公网共享同一套 3 次探活门禁与平滑切流，0 抖动、0 `ECONNREFUSED`。
   - 初始化 `new-api-upstream.inc` 先保持指向原 `3000` 并热重载（零影响）：
     ```bash
     ssh enjoyser-sg 'echo "proxy_pass http://127.0.0.1:3000;" > /opt/1panel/www/sites/api.enjoyser.net/proxy/new-api-upstream.inc && docker exec 1panel-openresty openresty -t && docker exec 1panel-openresty openresty -s reload'
     ```
3. **启动蓝槽 `3001` 并无缝切流**（在主仓库 `enjoyser-ai` 根目录执行统一脚本）：
   ```bash
   ./scripts/deploy-zero-downtime.sh --service new-api --tag latest --drain-seconds 90
   ```
4. **排空旧单容器**：切流 90–120 秒后，确认旧 `3000` 已无活跃流式请求，再优雅停止原单容器 `new-api`。

---

## 4. 日常更新与秒级回滚

1. **推送 `main` 触发 GHCR 自动构建**：
   - 等待 GitHub Actions `build-ghcr.yml` 推送 `ghcr.io/bobby0403/new-api:latest` 完成。
   - 合并上游 `QuantumNous/new-api` 时务必走 `.agents/skills/sync-upstream/scripts/sync_upstream.py`，保护 `hideInPricing` 与异步任务退款对账逻辑。
2. **零断线一键发布**（可先加 `--dry-run` 预览）：
   ```bash
   # 在 enjoyser-ai 仓库执行
   ./scripts/deploy-zero-downtime.sh --service new-api --tag latest --drain-seconds 90
   ```
3. **发布后验收**：
   ```bash
   curl -sS -o /dev/null -w "NEW_API_HTTP=%{http_code}\n" https://api.enjoyser.net/api/status
   # 校验公开定价接口不暴露中转插件渠道名（如 Kie AI）
   curl -sS https://api.enjoyser.net/api/pricing | grep -qi "kie" && echo "WARN: Kie exposed in /api/pricing" || echo "PRICING_CLEAN=OK"
   ```
4. **1 秒无感回滚**：
   ```bash
   ./scripts/deploy-zero-downtime.sh --service new-api --rollback
   ```
