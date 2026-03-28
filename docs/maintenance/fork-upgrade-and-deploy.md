# Sub2API Fork 升级与部署手册

适用仓库：

- `origin`: `git@github.com:2906189044/sub2api-fork.git`
- `upstream`: `git@github.com:Wei-Shaw/sub2api.git`

适用服务器：

- `yifei-server3`
- 应用目录：`/opt/sub2api-deploy`
- 源码构建目录：`/opt/sub2api-worker-http-src`

当前自定义能力：

- `worker_http` 邮件 provider
- 固定发件地址：`no-reply@auth.7ontop.eu.cc`

## 目标

这套流程的目标是：

1. 跟进 `upstream/main` 的更新
2. 保留 fork 里的自定义功能
3. 用独立镜像发布到 `yifei-server3`
4. 出问题时可以快速回滚

## 分支约定

- `main`
  - 尽量保持接近上游
  - 只用于同步 `upstream/main`
- `feature/worker-http-email-provider`
  - 当前私有功能分支
  - 自定义能力先保留在这里
- 后续新增私有功能
  - 每个功能单独开 `feature/...`
  - 不要直接在 `main` 上堆改动

## 日常查看

查看远程：

```bash
git remote -v
```

查看当前分支：

```bash
git branch --show-current
```

查看上游更新：

```bash
git fetch upstream
git log --oneline HEAD..upstream/main
```

## 升级流程

### 1. 同步最新代码

先更新本地远程信息：

```bash
git fetch origin
git fetch upstream
```

把本地 `main` 对齐到最新上游：

```bash
git checkout main
git pull --ff-only origin main
git merge --ff-only upstream/main
git push origin main
```

说明：

- 这里要求 `main` 尽量只做同步，不放私有开发
- 如果 `main` 被改脏了，不要强推覆盖，先检查原因

### 2. 把私有功能重放到新版本上

当前私有功能分支是：

```bash
git checkout feature/worker-http-email-provider
```

推荐优先用 `rebase`：

```bash
git rebase main
```

如果遇到冲突：

```bash
git status
```

逐个解决后继续：

```bash
git add <冲突文件>
git rebase --continue
```

如果本次升级冲突太多，改用 `merge` 也可以：

```bash
git merge main
```

处理原则：

- 优先保留上游的新行为
- 自定义能力继续保持“外挂式扩展”
- 不要为了省事把上游整段代码覆盖回旧版本

### 3. 回归验证

本地先跑和本次私有功能直接相关的测试：

```bash
export PATH="/opt/homebrew/bin:$PATH"
cd backend
go test -tags unit ./internal/service -run 'TestSettingService_UpdateSettings_PersistsWorkerHTTPEmailConfig|TestEmailService_SendEmail' -count=1
go test -tags unit ./internal/server -run TestAPIContracts -count=1
```

如果升级碰到了别的模块，也要补跑对应测试。

### 4. 推送升级后的私有分支

```bash
git push origin feature/worker-http-email-provider
```

如果刚做过 `rebase`，通常需要：

```bash
git push --force-with-lease origin feature/worker-http-email-provider
```

只允许用 `--force-with-lease`，不要用裸 `--force`。

## 生产部署流程

### 1. 打包当前功能分支源码

在本地仓库根目录执行：

```bash
tar czf /tmp/sub2api-worker-http.tar.gz .
```

上传到服务器：

```bash
scp /tmp/sub2api-worker-http.tar.gz yifei-server3:/opt/sub2api-worker-http.tar.gz
```

服务器解包：

```bash
ssh yifei-server3 'rm -rf /opt/sub2api-worker-http-src && mkdir -p /opt/sub2api-worker-http-src && tar xzf /opt/sub2api-worker-http.tar.gz -C /opt/sub2api-worker-http-src --strip-components=1'
```

### 2. 构建私有镜像

```bash
ssh yifei-server3 'cd /opt/sub2api-worker-http-src && docker build -t sub2api:worker-http-v1 .'
```

如果是新的发布批次，可以改成新标签，例如：

- `sub2api:worker-http-v2`
- `sub2api:worker-http-20260328`

### 3. 切换生产 compose 到私有镜像

先备份：

```bash
ssh yifei-server3 'cd /opt/sub2api-deploy && cp docker-compose.yml docker-compose.yml.bak.$(date +%Y%m%d%H%M%S)'
```

再修改 `sub2api` 镜像：

```bash
ssh yifei-server3 'cd /opt/sub2api-deploy && sed -i "s#image: .*#image: sub2api:worker-http-v1#" docker-compose.yml'
```

注意：

- 只改 `sub2api` 这一个服务
- 不要改 `postgres` 和 `redis`
- 不要改别的项目的 `nginx` 或容器配置

### 4. 重启应用容器

```bash
ssh yifei-server3 'cd /opt/sub2api-deploy && docker compose up -d sub2api'
```

### 5. 发布后检查

检查容器状态：

```bash
ssh yifei-server3 'cd /opt/sub2api-deploy && docker compose ps'
```

检查健康接口：

```bash
ssh yifei-server3 'curl -fsS http://127.0.0.1:18080/health'
```

检查镜像是否正确：

```bash
ssh yifei-server3 'docker inspect sub2api --format "{{.Config.Image}}|{{.State.Status}}|{{.State.Health.Status}}"'
```

## Worker 邮件配置

当前线上使用这些设置项：

- `email_provider=worker_http`
- `worker_http_api_url=https://mailapi.7ontop.eu.cc/external/api/send_mail`
- `worker_http_from_name=Sub2API`
- `worker_http_token=<固定 sender token>`

数据库查看：

```bash
ssh yifei-server3 "docker exec sub2api-postgres psql -U sub2api -d sub2api -c \"SELECT key, CASE WHEN key='worker_http_token' THEN '<redacted>' ELSE value END AS value FROM settings WHERE key IN ('email_provider','worker_http_api_url','worker_http_token','worker_http_from_name','smtp_host','smtp_port','smtp_username','smtp_from') ORDER BY key;\""
```

如果需要重新写入：

```bash
ssh yifei-server3 "docker exec sub2api-postgres psql -U sub2api -d sub2api -c \"INSERT INTO settings (key, value, updated_at) VALUES ('email_provider', 'worker_http', NOW()), ('worker_http_api_url', 'https://mailapi.7ontop.eu.cc/external/api/send_mail', NOW()), ('worker_http_token', '<替换为真实 token>', NOW()), ('worker_http_from_name', 'Sub2API', NOW()) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW();\""
```

说明：

- 旧 SMTP 配置可以保留，作为备用
- 线上切换由 `email_provider` 决定

## 邮件联调验证

用注册验证码接口验证真实发信链路：

```bash
ssh yifei-server3 'curl -sS -X POST http://127.0.0.1:18080/api/v1/auth/send-verify-code -H "Content-Type: application/json" --data "{\"email\":\"wanjunma82+sub2apiworker@gmail.com\",\"turnstile_token\":\"\"}"'
```

预期返回：

```json
{"code":0,"message":"success","data":{"message":"Verification code sent successfully","countdown":60}}
```

查看队列发送日志：

```bash
ssh yifei-server3 'cd /opt/sub2api-deploy && docker compose logs --since=2m sub2api | tail -n 120'
```

关键成功日志示例：

- `Enqueued verify code task`
- `Worker 0 sent verify code`

## 回滚流程

如果新镜像有问题，先回到上一个可用镜像：

```bash
ssh yifei-server3 'cd /opt/sub2api-deploy && sed -i "s#image: sub2api:worker-http-v1#image: weishaw/sub2api:latest#" docker-compose.yml && docker compose up -d sub2api'
```

如果需要回到某个备份 compose：

```bash
ssh yifei-server3 'cd /opt/sub2api-deploy && cp docker-compose.yml.bak.<时间戳> docker-compose.yml && docker compose up -d sub2api'
```

回滚后仍然要重新检查：

```bash
ssh yifei-server3 'cd /opt/sub2api-deploy && docker compose ps && curl -fsS http://127.0.0.1:18080/health'
```

## 后续新增私有功能的规则

后面所有私有改动都按下面规则做：

1. 先从最新 `main` 开新分支
2. 每个功能一个 `feature/...` 分支
3. 优先新增 provider、adapter、settings、独立接口
4. 尽量不重写上游核心逻辑
5. 部署永远使用你的 fork 产出的私有镜像

不建议做的事：

- 直接在服务器源码上手改
- 长期在 `main` 上直接开发
- 为了赶时间把上游文件整块覆盖
- 用 `git push --force`

## 本次功能对应分支

- 分支：`feature/worker-http-email-provider`
- 提交：`6fc26f7e`

后面如果这个功能成熟并长期保留，建议把它合并进你的 `main`，然后继续按同样方式叠加新的私有功能。
