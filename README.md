# AI Agent 智能招聘系统

## 项目目录

```text
final_homework/
├── login-frontend/        # 统一登录入口
├── hr-frontend/           # HR 前端
├── user-frontend/         # 候选人前端
├── web-gin-service/       # Gin 网关服务
├── logic-grpc-service/    # gRPC 核心业务服务
├── api.md                 # 接口文档
├── db.md                  # 数据库文档
└── README.md
```

## 技术栈

- Go、Gin
- gRPC、Protobuf
- MySQL、GORM
- JWT
- 阿里云 OSS（私有 Bucket）
- Eino
- 阿里云百炼（兼容 OpenAI 接口）
- HTML / CSS / JavaScript

## 功能说明

### 1. 登录与注册
- 统一登录入口 `/login`
- 支持 HR / 候选人注册
- 登录后按角色自动跳转
- JWT 鉴权

### 2. HR 管理端
- 岗位发布、编辑、下架
- 候选人看板（关键词、状态、学历筛选）
- 候选人简历预览
- 面试安排（时间、方式、地点、会议链接、备注）
- 面试状态流转（安排、取消、完成）
- AI 助手查询岗位、投递、候选人、面试数据

### 3. 候选人端
- 浏览公开岗位
- 查看岗位详情并投递
- 维护个人资料
- 上传简历（PDF / DOC / DOCX）
- 简历预览
- 查看投递记录
- 接受 / 拒绝面试邀请

### 4. OSS 文件存储
- 简历存储在私有 OSS Bucket
- 数据库仅保存元信息与 object key
- 预览 / 下载使用短时签名 URL
- 密钥不写入代码

### 5. AI 对话（含 RAG 增强）
- 使用 Eino 实现 AI 问答
- 后端先查 MySQL 真实业务数据，再交给模型生成回答
- 对话记录入库，可恢复历史会话
- 针对“匹配/筛选/推荐”类问题触发 RAG 检索增强
- RAG 会结合结构化数据与简历文本信息

## 项目亮点

1. **两层服务架构清晰**  
   前端仅调用 Web 服务，Web 仅通过 gRPC 调用 Logic，职责边界明确。

2. **招聘流程闭环完整**  
   覆盖岗位发布、投递、筛选、面试安排、候选人确认到状态回写的全链路。

3. **简历预览能力完整**  
   HR 端与候选人端都支持简历预览；不同格式按浏览器能力进行兼容处理。

4. **AI 问答结合业务实数**  
   非纯聊天，回答基于真实岗位、投递、候选人、面试数据生成。

5. **RAG 简历智能分析**  
   在基础问答上增加检索增强能力，支持更细粒度候选人匹配与推荐场景。

6. **Docker 工程化部署**  
   使用 docker-compose 一键编排 `mysql + logic + web`，并采用多阶段构建减小镜像体积、优化构建缓存。

## 开发难点

1. **PDF 简历提取稳定性**  
   不同来源 PDF 结构差异大，单一解析方案容易失败。通过多层兜底与异常恢复保证服务稳定。

2. **私有 OSS 预览一致性**  
   浏览器对附件响应行为不一致（在线预览/直接下载），需要统一预览策略与代理流程。

3. **状态流转约束**  
   面试相关状态存在先后约束（如取消后不可再完成），需要前后端双重校验。

4. **跨端会话隔离**  
   HR 与候选人多端并行操作时，要避免 token 覆盖导致互踢问题。

## gRPC 服务说明

- `AuthService`：注册、登录
- `JobService`：岗位管理
- `CandidateService`：候选人资料、简历、投递
- `InterviewService`：面试安排与状态
- `AIChatService`：AI 对话、历史会话、RAG 增强

## 本地启动方式

### 1）配置环境变量

`logic-grpc-service/.env`

```env
MYSQL_DSN=root:password@tcp(127.0.0.1:3306)/ai_recruit?parseTime=true&loc=Local
LOGIC_GRPC_ADDR=:9090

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

`web-gin-service/.env`

```env
SERVER_ADDR=:8080
JWT_SECRET=change-me
LOGIC_GRPC_ADDR=127.0.0.1:9090
```

### 2）启动服务

```powershell
cd logic-grpc-service
go run .

cd ../web-gin-service
go run .
```

### 3）访问

```text
http://127.0.0.1:8080/login
```

## Docker 启动方式

### 1）准备 Docker 环境变量文件（项目根目录）

```powershell
copy .env.docker.example .env
```

### 2）编辑根目录 `.env`
填入 OSS / AI 对应配置。

### 3）构建并启动

```powershell
docker compose up -d --build
```

### 4）查看状态与日志

```powershell
docker compose ps
docker compose logs -f mysql
docker compose logs -f logic-grpc-service
docker compose logs -f web-gin-service
```

### 5）访问

```text
http://127.0.0.1:8080/login
```

> 说明：当前 compose 使用 `3307 -> 3306` 端口映射，避免与本机已安装 MySQL 的 3306 冲突。

## 安全说明

- 所有密钥仅放 `.env`，不提交仓库
- OSS 使用私有 Bucket
- 简历访问使用短时签名 URL
- HR 仅可访问本人岗位相关数据
- 候选人仅可访问本人资料、简历、投递与面试数据
