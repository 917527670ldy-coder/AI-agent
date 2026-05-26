# AI Agent 智能招聘系统

一个基于 `Gin + gRPC` 的招聘业务系统，包含 HR 端、候选人端、统一登录入口，以及支持业务数据增强的 AI 对话能力（含 RAG）。

## 项目结构

```text
AI agent -ldy/
├── login-frontend/        # 统一登录入口页
├── hr-frontend/           # HR 前端页面
├── user-frontend/         # 候选人前端页面
├── web-gin-service/       # HTTP 网关（鉴权、路由、转发到 gRPC）
├── logic-grpc-service/    # 核心业务服务（MySQL / OSS / AI）
├── docker-compose.yml
├── api.md
├── db.md
└── README.md
```

## 技术栈

- Go 1.24
- Gin
- gRPC + Protobuf
- GORM + MySQL 8
- JWT
- 阿里云 OSS（私有 Bucket）
- 阿里云百炼兼容 OpenAI 接口（对话 + 向量模型）
- HTML / CSS / JavaScript

## 系统架构

- 浏览器只访问 `web-gin-service`（HTTP）。
- `web-gin-service` 负责静态页托管、JWT 鉴权、角色权限控制、参数校验与 gRPC 调用。
- `logic-grpc-service` 负责业务规则、数据库读写、简历存储与 AI 服务编排。

## 核心功能

### 认证与权限

- 统一登录入口：`/login`
- HR / 候选人注册与登录
- JWT 鉴权
- 基于角色的接口隔离（`hr` / `candidate`）

### HR 端

- 岗位创建、编辑、关闭
- 岗位列表与 HR 首页汇总（`/api/hr/summary`）
- 投递列表与状态更新
- 候选人简历预览与下载（签名 URL）
- 面试创建、查询、状态流转
- AI 助手对话与历史会话

### 候选人端

- 公开岗位浏览与详情查看
- 个人资料维护
- 简历上传与预览（PDF / DOC / DOCX）
- 岗位投递、投递记录查询
- 面试列表与候选人侧状态更新
- 候选人首页汇总（`/api/candidate/summary`）

### AI 能力（含 RAG）

- 对话记录入库并支持历史查询
- 基于真实业务数据（岗位/投递/候选人/面试）回答
- 对匹配类问题结合结构化信息与简历文本做检索增强

## gRPC 服务

- `AuthService`：注册、登录、用户信息
- `JobService`：岗位管理
- `CandidateService`：候选人资料、简历、投递
- `InterviewService`：面试管理与状态流转
- `AIChatService`：AI 对话、历史记录、RAG 增强

## 本地开发启动

### 1. 前置条件

- Go（建议与 `go.mod` 一致）
- MySQL 8（本地默认端口 `3306`）

### 2. 配置环境变量

分别在两个服务目录下创建 `.env` 文件。

`logic-grpc-service/.env` 示例：

```env
LOGIC_GRPC_ADDR=:9090
MYSQL_DSN=root:password@tcp(127.0.0.1:3306)/ai_recruit?parseTime=true&loc=Local

OSS_ENDPOINT=oss-cn-hangzhou.aliyuncs.com
OSS_BUCKET=your-private-bucket
OSS_ACCESS_KEY_ID=your-access-key-id
OSS_ACCESS_KEY_SECRET=your-access-key-secret

AI_PROVIDER=bailian
AI_API_KEY=your-ai-api-key
AI_BASE_URL=https://dashscope.aliyuncs.com/compatible-mode/v1
AI_MODEL=qwen-plus
AI_EMBEDDING_MODEL=text-embedding-v4
```

`web-gin-service/.env` 示例：

```env
SERVER_ADDR=:8080
JWT_SECRET=change-me
LOGIC_GRPC_ADDR=127.0.0.1:9090
```

### 3. 启动服务

```powershell
cd logic-grpc-service
go run .

cd ../web-gin-service
go run .
```

### 4. 访问入口

- 登录页：`http://127.0.0.1:8080/login`
- HR 页面：`http://127.0.0.1:8080/hr`
- 候选人页面：`http://127.0.0.1:8080/user`

## Docker 启动

项目根目录 `docker-compose.yml` 会编排：

- `mysql`（对外 `3307 -> 3306`）
- `logic-grpc-service`（`9090`）
- `web-gin-service`（`8080`）

### 1. 准备根目录 `.env`

根目录 `.env` 用于 compose 注入（主要是 `JWT_SECRET`、OSS、AI 配置）。

### 2. 构建并启动

```powershell
docker compose up -d --build
```

### 3. 查看状态

```powershell
docker compose ps
docker compose logs -f mysql
docker compose logs -f logic-grpc-service
docker compose logs -f web-gin-service
```

### 4. 访问

`http://127.0.0.1:8080/login`

## 文档索引

- 接口文档：`api.md`
- 数据库文档：`db.md`

## 安全建议

- 不要将任何真实密钥提交到仓库
- 生产环境请更换 `JWT_SECRET`
- OSS 建议使用最小权限子账号
- 简历访问使用短时签名 URL，避免公开暴露对象地址

### 5. 项目亮点

1. 双服务分层清晰（Web 网关 + Logic 核心服务）  
   Web 层负责鉴权、路由与协议转换；Logic 层负责业务规则、数据处理、AI/RAG，实现职责解耦，便于维护与扩展。

2. 招聘业务闭环完整  
   覆盖“岗位发布 -> 候选人投递 -> 简历查看 -> 面试安排 -> 状态流转 -> AI辅助分析”的完整链路，贴近真实招聘系统流程。

3. AI 与业务真实数据深度结合  
   AI 回答不是通用闲聊，而是通过工具读取 MySQL 的岗位/投递/面试/候选人信息，保证回答可追溯、可验证。

4. RAG 检索增强支持简历分析场景  
   将结构化业务数据与简历文本融合入索引，支持“候选人项目亮点、技能证据、岗位匹配”等细粒度分析。

5. 会话可追踪与可回放  
   AI 问答消息持久化，前端支持“首次进入默认空白 + 手动查看历史记录”，减少界面噪声并保留审计能力。

---

### 6. 技术难点与解决方案

1. 难点：Agent 回答容易偏离业务事实  
   解决方案：
   - 在系统提示词中明确“必须基于工具返回数据回答”；
   - 将关键查询能力封装为标准工具（概览、候选人搜索、RAG证据检索）；
   - 模型不可用时降级到系统事实摘要，保证可用性。

2. 难点：RAG 检索出现“串人”问题  
   解决方案：
   - 从用户问题中识别候选人姓名；
   - 检索阶段增加候选人维度过滤；
   - 对“简历内容类问题”强制引导优先调用 `retrieve_rag_evidence`。

4. 难点：简历格式不统一（PDF / DOCX）导致解析差异  
   解决方案：
   - 基于 Eino 文档解析链处理多类型输入；
   - PDF 使用 Eino-ext parser；
   - DOCX 增加自定义解析器读取 `word/document.xml`，统一清洗为可索引文本。

5. 难点：RAG 索引重建成本与一致性平衡  
   解决方案：
   - 计算 `sourceVersion`（岗位/投递/简历更新时间快照）；
   - 仅在版本变化时重建索引；
   - 索引入库持久化，避免每次问答都重新 embedding。

