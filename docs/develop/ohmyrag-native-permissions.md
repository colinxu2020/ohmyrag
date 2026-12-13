# ohmyrag 原生权限系统（设计稿）

状态：设计稿，待确认后分批实现。

## 1. 目标

把公司内部 AI 助手的知识库权限做成 ohmyrag 自己的一部分，而不是在外面加一层代理。ohmyrag 的每个入口都自动受同一套规则约束：网页、HTTP API、检索、打开分块和引用、MCP 工具。

要满足的规则（沿用此前定下的六项决定）：

- 文档级权限：可以授权给**用户、组、部门**；授权给部门等于授权给它的整个子树。
- 每篇文档限定可以发给哪些云端模型（`deepseek`、`openai`），默认只允许 DeepSeek；为空表示只给员工看，不交给任何模型。
- 给大模型用的检索只在服务端做，发往哪个模型由服务端固定，不由调用方决定。
- 部门管理员只管理归属于自己管理范围内部门的资源；可以授权给范围外的人和部门，但授权给范围外的组需要超级管理员。持有管理范围的账号只由超级管理员管理。
- 检索审计记录提问原文，只有超级管理员能看，保留 30 天。
- 权限随时生效：停用员工、调整部门或组、修改授权，下一次请求即生效，不依赖缓存。

## 2. 已定的两项选择

1. **人员和组织留在 phase1-server**。员工、部门、组、管理范围都由 phase1-server 管理；ohmyrag 每次请求都向它确认身份，不另存一份组织数据。
2. **授权挂在数据集上，文档可以单独覆盖**。数据集带默认授权和默认可发往的模型，新文档继承；单篇文档可以改成自己的授权列表。

## 3. 身份：员工怎么成为 ohmyrag 的用户

- ohmyrag 的认证中间件（`internal/handler/auth.go`）在现有的两种令牌（登录令牌、API 令牌）之外，增加第三种：**phase1-server 签发的员工令牌**。
- 识别到员工令牌时，ohmyrag 用自己的服务令牌（phase1-server 的 `authz` 权限范围）调用 `POST /internal/v1/authz/introspect`，拿到：员工 ID、是否超级管理员、授权标签（`u:<用户>`、`g:<组>`、`d:<部门及其所有上级>`）。每个请求都查一次，不缓存。
- ohmyrag 内部仍然需要一个 `user` 行（文档的创建者、拥有者等字段都指向它）：第一次见到某个员工时，自动建一个**影子用户**，用 phase1-server 的员工 ID 关联，放进唯一的公司租户。影子用户没有密码，不能用 ohmyrag 自己的方式登录。
- 授权标签放进请求上下文（与 `permission.WithIdentity` 并列），权限判断只看标签，不看 ohmyrag 的租户角色。
- ohmyrag 自带的注册、邮箱登录对员工关闭；只保留运维用的超级用户。

**第 2 批已实现**（本分支）：

- 新包 `internal/phase1`：调用 introspect；员工令牌无效返回 `ErrInvalidToken`，phase1-server 连不上、出错或不接受我们的服务令牌返回 `ErrUnavailable`（不会被误报成令牌无效）。
- `UserService.ResolveEmployeeToken`：每次请求都查 phase1-server；影子用户的 ID 是员工 UUID 去掉横线（ohmyrag 的用户 ID 正好是 32 位十六进制），`login_channel = phase1`，没有密码；第一次出现时自动加入公司租户，角色为普通成员；显示名随 phase1-server 更新。已有的 ohmyrag 原生用户占用同一个 ID 时拒绝登录。
- 认证中间件：ohmyrag 自己的两种令牌都不认时，才尝试员工令牌；phase1-server 不可用返回 503。员工的授权标签放进请求上下文（`permission.WithPrincipals`），第 3 批的权限判断读它。`/api/v1/mcp` 走同一个中间件，所以员工令牌也能用；单独端口的 MCP 服务留到第 4 批。
- 配置（`service_conf.yaml` 的 `phase1:` 段，或环境变量 `RAGFLOW_PHASE1_<KEY>`）：

  ```yaml
  phase1:
    url: http://<phase1-server 内网地址>:8000   # 不填则不接受员工令牌
    service_token_file: /run/secrets/phase1_service_token   # phase1-server 上 authz 权限的服务令牌
    tenant_id: <公司租户 ID>                      # 所有员工加入的 ohmyrag 租户
    timeout_seconds: 5
  ```

需要 phase1-server 配合的改动（单独的小 PR，只加字段，兼容）：

- introspect 返回里加上管理范围（`admin_scope_department_ids`），供 ohmyrag 判断部门管理员能管哪些数据集。
- 新增内部接口：按关键字搜索用户、组、部门（给授权界面选人用），以及按 ID 取名称（授权列表显示名称）。

## 4. 授权数据（ohmyrag 自己的表）

| 表 / 字段 | 说明 |
|---|---|
| `resource_grant` | `resource_kind`（`dataset` / `document`）、`resource_id`、`principal_type`（`user` / `group` / `department`）、`principal_id`。一条授权一行 |
| 数据集新增字段 | `owner_department_id`（归属部门，决定哪些部门管理员能管它）、`allowed_providers`（默认 `["deepseek"]`） |
| 文档新增字段 | `acl_mode`：`inherit`（用数据集的授权和模型，默认）或 `override`（用文档自己的）；`allowed_providers`（只在 `override` 时有效） |

- 文档的**生效授权** = `override` ? 文档自己的授权 : 所属数据集的授权。生效模型同理。
- 表结构变更走 ohmyrag 自己的迁移（`internal/migration`），并同步更新 `docs/administrator/upgrade_and_migration/database_change_log.md`。
- 授权变更写审计（谁、什么时候、改成了什么），长期保留。

## 5. 判定：放进 `internal/permission`

ohmyrag 的权限包已经有可替换的策略（`newPolicy` → `communityPolicy`，企业版走 `newPolicyEE`）。我们新增一个 `ohmyragPolicy` 作为默认策略：

- **读文档**：文档和数据集都有效，生效授权里至少有一个标签和员工的授权标签相同；如果这次读取要交给某个模型，该模型还必须在生效模型列表里。
- **读数据集**：员工能读其中至少一篇文档，或数据集默认授权匹配。
- **写 / 管理**（上传、删除、改授权）：超级管理员；或部门管理员，且数据集的归属部门在他的管理范围内。授权给范围外的组时要求超级管理员。
- **范围查询**：`ListReadableDocumentIDs` / `Scope` 用一条 SQL 把“授权标签 ∩ 生效授权”换成文档 ID 列表。检索链路（`internal/service/dataset/search.go`）已经按这个列表过滤；列表为空时用现有的“无匹配”哨兵 ID，**绝不退化成不过滤**。
- **结果复查**：检索结果返回后，在新的查询里按当前授权再过滤一遍（检索期间授权可能被收回）。

**第 3 批已实现**：

- 表结构（`AutoMigrate` 自动建，已写入 `database_change_log.md`）：新表 `resource_grant`（`resource_kind`、`resource_id`、`principal_tag`，授权直接存标签，如 `d:<部门>`）；数据集加 `owner_department_id`、`allowed_providers`（默认 `deepseek`）；文档加 `acl_mode`（`inherit` / `override`）、`allowed_providers`。
- `ohmyragPolicy` 成为默认策略（内嵌社区策略）。只有带员工身份（`Principals`）的请求按授权判断，ohmyrag 自己的用户仍按原规则。
- 两条路径保证同一套规则：`databaseSource.GetResources` 按当前员工改写数据集 / 文档资源（能管理 → 拥有者，全部操作；有授权 → 只读共享；否则 → 拒绝），因此单个检查、逐个筛选、权限展示都一致；`QueryScope` 用 SQL 处理数据集列表和每个数据集的可读文档列表（检索靠它过滤）。只看公司租户，不跨租户。
- 文件管理里和数据集关联的原始文件：对员工去掉“整个租户可见”的共享，避免绕过授权。
- 员工检索结束后按当前授权复查命中的文档（`recheckReadableHits`），检索期间被收回的不返回。
- 员工改数据集（新建、修改、删除等）要求是超级管理员或有管理范围（`CheckDatasetRole`）；具体能改哪个数据集再按归属部门判断。员工的 API 令牌一律拒绝。
- 暂未做：新建数据集时设置归属部门、管理授权的接口（第 5 批）。在此之前，部门管理员新建的数据集没有归属部门，只有超级管理员能管理。

**第 4 批已实现**：

- 请求上下文可以带上“这次检索的段落要发给哪个模型”（`permission.WithModelProvider`）。带了的时候，员工只能读到允许发给这个模型的文档：覆盖型文档看自己的 `allowed_providers`，继承型看数据集的。管理员也一样受限。SQL 范围查询和逐个检查用的是同一条规则；模型名不认识或为空时一律匹配不到。
- MCP 检索工具：员工调用时，模型由配置 `mcp.kb_provider`（或 `RAGFLOW_MCP_KB_PROVIDER`，只能是 `deepseek` / `openai`）固定，调用方不能指定；没配置时拒绝员工通过 MCP 检索。ohmyrag 自己的用户不受影响。
- 单独端口的 MCP 服务也接受员工令牌，并保留员工的授权标签（新增 `mcp.NewIdentityHandler`，解析身份后返回完整的请求上下文）。

**第 5 批（接口）已实现**，网页界面另开 PR：

| 接口 | 说明 |
|---|---|
| `POST /api/v1/datasets` | 新增可选字段 `owner_department_id`、`allowed_providers`。部门管理员必须填自己管理范围内的部门；超级管理员可以不填；不填 `allowed_providers` 时默认 `["deepseek"]`，填空数组表示不发给任何模型。 |
| `GET` / `PUT /api/v1/datasets/:dataset_id/acl` | 读取 / 修改数据集的归属部门、允许的模型、授权列表。只有能管理该数据集的员工可用；`PUT` 里没给的字段保持不变，`grants` 给了就整体替换。 |
| `GET` / `PUT /api/v1/documents/:id/acl` | 读取 / 修改文档的 `acl_mode`（`inherit` / `override`）、自己的模型列表和授权列表。要求能管理文档所在的数据集。 |
| `GET /api/v1/acl/principals?q=&type=&limit=` | 搜索可以授权的人员、组、部门（给选人界面用）。只有管理员可用；部门管理员只会看到归属在自己范围内的组。 |

规则：授权对象必须在 phase1-server 里存在（员工须在职）；部门管理员新加的组必须归属在自己范围内（超级管理员加的保留不受影响）；数据集归属部门只能改成自己管理的部门；模型只能是 `deepseek`、`openai`。返回的授权列表带名称，phase1-server 里已经不存在的对象标 `missing`。授权变更的审计记录放在第 6 批。

**第 6 批已实现**：

- `retrieval_audit`：每次员工检索记一行：员工、用途（`display` 给员工看 / `model` 发给模型，带模型名 / `retrieval_test` 管理员的检索测试）、**提问原文**、检索的数据集、返回了哪些文档、命中条数。写不进审计时不返回检索结果。ohmyrag 自己的用户不记录。
- 保留期：`phase1.retrieval_audit_days`（默认 30 天）；API 服务启动后每天删除过期记录，多个实例同时跑也没问题。
- `grant_audit`：每次改归属部门、允许的模型、继承 / 覆盖、授权列表，在同一个事务里记一行，只记改动的字段（改前、改后）；没有实际变化不记；被拒绝的修改不留记录。长期保留。
- 查看：`GET /api/v1/acl/audit/retrievals`（筛选 `employee_id`、`purpose`、`since` / `until` 毫秒时间戳、`page`、`page_size`）和 `GET /api/v1/acl/audit/grants`（筛选 `employee_id`、`resource_kind`、`resource_id`、时间、分页），**只有超级管理员能看**，只看本租户。

## 6. 各个入口

| 入口 | 规则 |
|---|---|
| 数据集、文档列表 | 只列出能读的 |
| 检索、检索测试 | 只在能读的文档里检索；结果复查 |
| 打开分块、引用、下载原文 | 每次都按当前授权检查 |
| MCP 检索工具 | 用员工令牌；发往的模型由 ohmyrag 配置固定（`mcp.kb_provider`，例如 `deepseek`），只返回允许发给该模型的文档 |
| 上传、删除、改授权 | 按第 5 节的写 / 管理规则 |

员工的请求都经主服务器转发到 ohmyrag，员工和模型不直接连 ohmyrag。

## 7. 审计

- 新表 `retrieval_audit`：时间、员工、入口（网页 / API / MCP）、目标模型、提问原文、命中的文档 ID。
- 只有超级管理员能查看；每天清理超过 30 天的记录。
- 授权变更的审计单独存放，长期保留。

## 8. 分批实现

| 批次 | 仓库 | 内容 |
|---|---|---|
| 1 | phase1-server | introspect 加管理范围；内部的人员 / 组 / 部门搜索和取名接口 |
| 2 | ohmyrag | 员工令牌认证、影子用户、公司租户、关闭员工注册 |
| 3 | ohmyrag | 授权表和迁移、`ohmyragPolicy`、范围查询、结果复查，以及对应测试 |
| 4 | ohmyrag | 模型限制和 MCP 检索工具 |
| 5 | ohmyrag | 授权管理接口和网页界面（选人、看谁能读、改授权） |
| 6 | ohmyrag | 检索审计和 30 天清理 |

设计稿和第 2 批在同一个分支上；之后每批一个分支、一个 PR。测试按 ohmyrag 的约定写 Go 测试（`bash build.sh --test`），构建和测试都在服务器上做，不在开发机上跑服务。

## 9. 待确认

- ohmyrag 目前是**公开仓库**。权限逻辑本身可以公开，但公司相关的配置（地址、模型、部门名）不能进仓库；是否改成私有由仓库所有者决定。
- ohmyrag 自带的网页由谁使用：建议只给管理员和运维用（管理数据集、文档和授权），员工只通过我们的客户端使用知识库。
