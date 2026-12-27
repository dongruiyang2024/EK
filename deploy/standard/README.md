# EK 独立部署标准版 · 安装与恢复

本目录用于单家企业的隔离安装。交付对象包括五个运行镜像、配置检查、迁移清单、备份工具、[管理员手册](admin.md)和返修演示文件。企业账户运行在服务方的 Sub2API，客户服务器不安装网关数据库。不要把客户凭据写入仓库、构建上下文、浏览器或客服工单。

## 版本与边界

| 组件 | 本次固定版本 |
| --- | --- |
| EK 应用、前端、解析服务 | 源码 `3e1de4132e1612ea1cddf3ba2eee55015bba99b9`，数据库迁移至 129 |
| 检索及数据库 | `paradedb/paradedb:v0.25.11-pg17`，同库保存向量和关键字索引 |
| 任务队列 | `redis:7.0.15-alpine`，启用 AOF |
| 中心模型网关 | `api-product` [`0.2.7-oneapi.a4b4889c15c5`](https://github.com/dongruiyang2024/api-product/commit/a4b4889c15c5eb4ec5814f56349c085e1a73fb88)，迁移 `239_ek_companies.sql`、`240_ek_calls.sql` |

网关聊天分组只绑定原生 Chat Completions 的 OpenAI API Key 账号，禁止模型改写。使用探测已确认的原生路由，或在账号配置中强制直转。

打包时记录最终镜像 ID。每次交付保留原始包，恢复时加载同一包。两次重新构建的镜像不保证相同。网关由服务方独立发布。交付前核对网关版本、迁移记录与企业分组。网关主分支通过 CI 后自动发布，发布成功以阿里云应用容器健康检查为准。

**现场条件**　Linux 主机，Docker Engine、Compose v2、Python 3.9 以上、Bash、tar、sha256sum、独立数据盘和异机备份位置。交付时按客户文档体量和并发测试确定资源。构建机与运行机采用相同 CPU 架构。每家客户使用独立安装目录和唯一 Compose 项目名。执行前清除覆盖 .env 的环境变量。下文中的路径和域名为示例。

**网络**　企业反向代理负责 HTTPS、证书和访问范围，转发到本机 127.0.0.1:8088。流式问答关闭代理缓冲，上传上限与 50 MB 配置一致。数据库、Redis、解析服务不映射主机端口。运行机只允许应用访问经批准的模型网关 TCP 443 和必要的内部 DNS、授时等基础服务。由客户出口防火墙按容器实际出口实施白名单，Compose 本身不提供域名级限制。禁止直接访问外部模型、远程调试、公共文件链接和任意网址抓取。解析服务使用内部网络，离线前检查解析依赖已打入镜像。

**数据约定**　先书面确认允许处理的资料、上游服务及留存规则、每种用途的报价、输出限制、舍入和待核对时限。向量化可能外发全文，问答可能外发问题、对话上下文和检索片段。标准镜像关闭前端 Nginx 访问日志。应用默认记录 4xx 和 5xx 请求，调至 info 可查看成功请求。请求日志只保留时间、级别、请求号、路由模板、状态码和耗时。外层代理也要排除查询串、邀请链接和来源页。关闭追踪与模型调试，网关和代理禁止记录正文、请求头凭据与响应体。用虚构标记在应用、解析器、网关及代理日志中检查。未通过前只允许用演示资料。

## 1. 构建与交接

在具备构建网络和 Docker 的打包机，从仓库根目录执行。脚本按固定提交导出源码并生成镜像包，临时构建目录会打印在控制台。完成后按本机流程清理该临时目录。

```bash
bash deploy/standard/bundle.sh /srv/releases/ek-3e1de413
```

将整个发行目录经受控渠道交付，另行核对 SHA256SUMS 的来源。系统密钥在客户机上生成。网关运营应先核实专用分组、真实模型返回的 token、硬上限和费率，绑定独立企业并签发部署凭据。聊天用途为 knowledge_qa、query_rewrite、session_title、document_summary、document_auto_tag、question_generation。向量用途为 query_embedding、index。只开放已验证的用途，无默认售价。未收到可信用量的记录由运营在「EK 企业账户 → 未结调用」核对。确认上游结束后再结算或释放。

## 2. 新装

在干净主机的本地终端操作，先不接企业公网或正式流量。使用有权管理此实例及读取其上传文件的专用运维账号。

```bash
cd /srv/releases/ek-3e1de413
sha256sum -c SHA256SUMS
docker image load -i images.tar
while read -r name expected; do
  test "$(docker image inspect --format '{{.Id}}' "$name")" = "$expected" || exit 1
done < images.lock
python3 config.py init /srv/ek/customer-a
cp compose.yaml images.lock /srv/ek/customer-a/
```

通过受控编辑器填入实例目录中的 .env。EK_GATEWAY_URL 只填 HTTPS 源地址，EK_DEPLOYMENT_TOKEN 填本企业独立凭据。EK_CHAT_MODEL、EK_EMBEDDING_MODEL、EK_EMBEDDING_DIMENSION 必须与网关费率、向量索引一致。不要填入供应商密钥。SYSTEM_AES_KEY 必须原样保留，丢失会导致数据库中加密字段无法恢复。分别保管签名、JWT、数据库、Redis、gRPC 密钥。不要把 .env 提交到版本库。

仅首次引导时，限制访问者为指定安装人。在 .env 设置 ADMIN_EMAIL 为首位系统管理员的邮箱，临时设置 DISABLE_REGISTRATION=false。检查准备完成后才启动。下面是客户安装指令，本次开发未执行启动。

```bash
python3 config.py check /srv/ek/customer-a --bootstrap
cd /srv/ek/customer-a
docker compose config --quiet
docker compose up -d --wait
```

通过受限入口用该邮箱注册。此时将 DISABLE_REGISTRATION 改回 true，保留 ADMIN_EMAIL 并执行 `docker compose up -d --wait --force-recreate app frontend`。系统中尚无管理员时，启动引导会提升该账号。退出后重新登录，确认能进入系统用户管理与企业账户。清空 ADMIN_EMAIL，再次一同重建 app 和 frontend，让前端代理重新解析应用地址。若原库已有管理员，使用原管理员交接，不通过环境变量抢占。核查系统设置里的实际注册策略，数据库设置可能覆盖环境默认值，用未登录浏览器验证公开注册已关闭。

```bash
release=/srv/releases/ek-3e1de413
python3 "$release/config.py" check .
docker compose ps
docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U ek -d ek < "$release/check.sql"
```

确认模型白名单仅含内置文本与向量模型。逐库复核检查结果，历史绑定不能仅改 ID 沿用旧向量。邀请已有成员，按[管理员手册](admin.md)逐项试用，再开放反向代理。不要把包含凭据的 `docker compose config` 展开结果输出到工单。

## 3. 停写和备份

与企业确认备份频率、保留周期、允许丢失的数据时长和恢复负责人。至少在升级、权限迁移和密钥变更前另做一次。先关闭外部入口、暂停定时导入和所有写入，核对运行、排队和待重试任务，等待已接受的任务完成，记录异常任务、最近撤权清单、网关余额及未结调用。确认没有其他写入者，禁止边写边打包。不要将 Redis 历史任务作为恢复输入。

```bash
set -euo pipefail
umask 077
cd /srv/ek/customer-a
release=/srv/releases/ek-3e1de413
dest=/mnt/encrypted-backup/customer-a-$(date +%Y%m%d-%H%M%S)
docker compose stop frontend app docreader
docker compose exec -T postgres pg_dump -U ek -d ek -Fc --no-owner > "$dest.dump"
docker compose exec -T postgres pg_restore --list < "$dest.dump" >/dev/null
bash "$release/snapshot.sh" pack . "$dest.dump" "$dest"
bash "$release/snapshot.sh" verify "$dest"
```

备份含数据库、上传原件、.env、Compose 和镜像清单，须保存到受限加密介质并复制到异机。按企业保留规则处置中间的 .dump 文件。发行包另存，配置密钥按双方约定密封交接。记录备份时间和哈希，验证实际可恢复后再按维护计划恢复流量。

## 4. 异机恢复与升级

1. 在新主机用原发行包校验并导入镜像。隔离入口并阻断模型出站。确保旧主机不会同时写入。选择未使用的目录、项目名和空数据卷。先恢复原版本，再对单独副本演练升级。
2. 使用下列命令。脚本拒绝覆盖已有目录，数据库恢复不使用 clean。遇到损坏、缺少扩展、密钥或迁移异常立即停止。不要手工跳过迁移版本。

```bash
set -euo pipefail
release=/srv/releases/ek-3e1de413
backup=/mnt/encrypted-backup/customer-a-YYYYMMDD-HHMMSS
bash "$release/snapshot.sh" unpack "$backup" /srv/ek/recovery-a
cd /srv/ek/recovery-a
export COMPOSE_PROJECT_NAME=ek-recovery-a
python3 "$release/config.py" check .
docker compose config --quiet
docker compose up -d --wait postgres
docker compose exec -T postgres pg_restore -U ek -d ek --single-transaction --exit-on-error --no-owner < "$backup/database.dump"
```

3. 对同版恢复，验证数据库版本、文件数量、抽样原件哈希和解密。升级时在另一新目录从同一备份重复恢复，使用新版校验过的 compose.yaml 和 images.lock，保留原 .env 及上传资料。仅在副本启动 app 及依赖，保持外部入口和模型出口关闭。自动迁移完成后停 app，检查 schema_migrations 无 dirty。旧版迁入标准版时先核对表结构与密钥格式，不重新生成已有密钥。
4. 运行 permissions-review.sql。核实每个库的空间、成员关系 ID、原管理人、分享和旧助手。经业务负责人确认后在同一 psql 会话创建临时表并导入审核通过的 CSV。CSV 仅含 tenant_id、kb_id、manager_id 三列，首行为列名，manager_id 为成员关系 ID。不得将未审核成员或其他空间成员填入。示例使用已将脚本与 CSV 复制到数据库容器 /tmp 的现场会话。

```sql
CREATE TEMP TABLE ek_review(tenant_id bigint,kb_id varchar(36) PRIMARY KEY,manager_id bigint);
\copy ek_review FROM '/tmp/approved.csv' CSV HEADER
\i /tmp/permissions-import.sql
\i /tmp/permissions-review.sql
\i /tmp/check.sql
```

5. 导入只赋予管理与授权，业务权按原范围与经批准的新范围取交集。旧库没有有效规则时标准版拒绝访问。禁止通过撤掉标准版配置放开旧权限。核对未完成导入、旧助手、临时库与已弃用的历史索引。不要将历史向量或记忆当作业务库接回。旧模型或维度变化时记录需要重建的文件、预计费用和时间，由企业确认后再创建新索引。
6. 在恢复副本补齐备份之后的离职、撤权和角色变更，核对已失效凭据及共享链接。停用旧主机或隔离其出站，必要时由运营重签凭据。**企业余额和未结调用以中心网关为准，不随客户库恢复。** 不恢复旧队列，不自动重发待处理任务。先核对已结调用和剩余占用，人工决定是否重新解析。
7. 先用受控测试账号确认五项授权、文件访问、历史、模型管理入口限制。再仅放行获准的网关出口，复核演示资料的问答、来源和费用，最后恢复正式入口。记录恢复耗时、失败项和签收人。

**回退**　停新版入口和写入，保留失败现场及新增记录。用原版镜像、原密钥和变更前完整备份，在另一空目录和数据库恢复，重新核对撤权和中心账本。回退会丢失备份之后的本地新增、编辑和删除，先确认差异及补录计划。不要将旧应用直接指向已升级数据库。

## 5. 签收记录

| 项目 | 现场填写 |
| --- | --- |
| 安装主机、镜像 ID、数据库版本与备份哈希 | |
| 企业账号、专用网关分组、模型维度、费率版本 | |
| 允许外发的内容、留存与日志检查 | |
| 系统管理员、备份与恢复责任人、密钥保管人 | |
| 试用账号、权限和撤权结果、问答引用、调用号与账单 | |
| 备份时间、恢复用时、回退差异、未结任务与处理人 | |
| 双方签收人和日期 | |

本地验收覆盖 Compose 解析、配置检查、两套独立 PostgreSQL 实例上的模拟旧表恢复、129 迁移与授权导入、文件与密钥比对、回退和损坏拒绝。现场仍需完成真实镜像构建、干净主机安装、客户副本迁移、异机整机恢复和真实模型核账。
