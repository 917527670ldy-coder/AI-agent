# API 接口说明

本文档记录 `web-gin-service` 暴露给前端的 HTTP 接口。前端只访问 Gin Web 服务；Web 服务再通过 gRPC 调用 `logic-grpc-service`。

## 通用说明

需要登录的接口必须携带请求头：

```text
Authorization: Bearer JWT_TOKEN
```

角色权限：

- `/api/hr/**`：仅 HR 可访问。
- `/api/candidate/**`：仅候选人可访问。
- `/api/jobs`、`/api/jobs/:id`：公开访问，只展示招聘中的岗位。

## 认证接口

### 注册

`POST /api/auth/register`

请求体：

```json
{
  "username": "hr001",
  "password": "123456",
  "role": "hr"
}
```

`role` 可选：

- `hr`
- `candidate`

响应：

```json
{
  "message": "register success"
}
```

### 登录

`POST /api/auth/login`

请求体：

```json
{
  "username": "hr001",
  "password": "123456"
}
```

响应：

```json
{
  "token": "JWT_TOKEN",
  "user": {
    "id": 1,
    "username": "hr001",
    "role": "hr"
  }
}
```

### 获取当前用户

`GET /api/auth/profile`

响应：

```json
{
  "user": {
    "id": 1,
    "username": "hr001",
    "role": "hr"
  }
}
```

## 岗位接口

### 公开岗位列表

`GET /api/jobs`

说明：游客和候选人都可以访问，只返回 `open` 状态岗位。

### 公开岗位详情

`GET /api/jobs/:id`

说明：只允许查看 `open` 状态岗位。

### HR 发布岗位

`POST /api/hr/jobs`

请求体：

```json
{
  "title": "Go 后端开发实习生",
  "description": "参与招聘系统后端开发",
  "requirements": "掌握 Go 基础语法，了解 MySQL",
  "location": "武汉",
  "salary": "150-200/天"
}
```

### HR 查看自己发布的岗位

`GET /api/hr/jobs`

### HR 修改岗位

`PUT /api/hr/jobs/:id`

请求体：

```json
{
  "title": "Go 后端开发实习生",
  "description": "参与招聘系统后端开发",
  "requirements": "掌握 Go 基础语法，了解 MySQL",
  "location": "武汉",
  "salary": "150-200/天",
  "status": "open"
}
```

`status` 可选：

- `open`：招聘中
- `closed`：已下架

### HR 下架岗位

`DELETE /api/hr/jobs/:id`

说明：不会物理删除岗位，只会把岗位状态改为 `closed`。

## 候选人资料与简历接口

### 获取候选人资料

`GET /api/candidate/profile`

### 保存候选人资料

`PUT /api/candidate/profile`

请求体：

```json
{
  "real_name": "李同学",
  "phone": "13800000000",
  "email": "me@example.com",
  "school": "中国地质大学",
  "education": "本科",
  "skills": "Go、Gin、MySQL",
  "project_experience": "做过课程管理系统"
}
```

### 上传简历

`POST /api/candidate/resume`

请求类型：

```text
multipart/form-data
```

字段：

```text
resume: 简历文件
```

限制：

- 支持 `.pdf`、`.doc`、`.docx`
- 最大 10MB
- 后端同时校验文件后缀和文件头，防止伪造后缀文件上传
- 文件上传到私有 OSS
- MySQL 只保存文件元信息和 OSS object key

### 查看当前简历信息

`GET /api/candidate/resume`

响应示例：

```json
{
  "exists": true,
  "resume": {
    "id": 1,
    "file_name": "resume.pdf",
    "file_type": ".pdf",
    "file_size": 102400,
    "created_at": "2026-05-11 10:00:00"
  }
}
```

### 预览当前简历

`GET /api/candidate/resume/preview`

说明：Web 网关通过 gRPC 调用 Logic 服务，由 Logic 返回一个短期有效的 OSS 签名 URL，前端用于 PDF/Word 简历预览或新窗口打开。

响应示例：

```json
{
  "preview_url": "https://...",
  "file_name": "resume.pdf",
  "file_type": ".pdf",
  "expires_in": 600
}
```

## 投递接口

### 候选人投递岗位

`POST /api/candidate/applications`

请求体：

```json
{
  "job_id": 1
}
```

投递前置条件：

- 岗位必须是 `open`。
- 候选人必须填写姓名、手机号、核心技能。
- 候选人必须已经上传简历。
- 同一候选人不能重复投递同一岗位。

### 候选人查看自己的投递

`GET /api/candidate/applications`

### HR 查看投递列表

`GET /api/hr/applications`

可选查询参数：

- `keyword`：按候选人姓名、账号、手机号、邮箱、学校、技能、项目经历、岗位名称模糊搜索。
- `status`：按投递状态筛选。
- `education`：按学历筛选。
- `job_id`：按岗位 ID 筛选。

示例：

```text
GET /api/hr/applications?keyword=Go&status=submitted&education=本科
```

### HR 更新投递状态

`PUT /api/hr/applications/:id/status`

请求体：

```json
{
  "status": "viewed"
}
```

状态：

- `submitted`：已投递
- `viewed`：已查看
- `interview`：进入面试
- `rejected`：不合适

状态流转限制：

- `submitted` 可以变为 `viewed`、`interview`、`rejected`。
- `viewed` 可以变为 `interview`、`rejected`。
- `interview` 只能变为 `rejected`。
- `rejected` 是终态。
- 已经有面试记录的投递不能再退回 `viewed`。

### HR 获取候选人简历预览链接

`GET /api/hr/applications/:id/resume-url`

说明：

- 后端会校验当前 HR 是否拥有该投递所属岗位。
- 校验通过后返回 10 分钟有效的 OSS 签名 URL。

响应示例：

```json
{
  "download_url": "https://...",
  "file_name": "resume.pdf",
  "expires_in": 600
}
```

## 面试接口

### HR 创建面试安排

`POST /api/hr/interviews`

请求体：

```json
{
  "application_id": 1,
  "interview_time": "2026-05-11 14:30",
  "mode": "offline",
  "location": "金山研究院A座301",
  "note": "请提前准备项目介绍"
}
```

说明：

- `mode` 可选 `online` 或 `offline`。
- 创建面试后，投递状态会自动变为 `interview`。

### HR 查看面试列表

`GET /api/hr/interviews`

### HR 更新面试状态

`PUT /api/hr/interviews/:id/status`

请求体：

```json
{
  "status": "done"
}
```

HR 可设置：

- `done`：已完成
- `cancelled`：已取消

### 候选人查看自己的面试

`GET /api/candidate/interviews`

### 候选人接受或拒绝面试

`PUT /api/candidate/interviews/:id/status`

请求体：

```json
{
  "status": "accepted"
}
```

候选人可设置：

- `accepted`：接受面试
- `rejected`：拒绝面试

面试状态说明：

- `scheduled`：已安排，等待候选人确认。
- `accepted`：候选人已接受。
- `rejected`：候选人已拒绝，终态。
- `done`：HR 标记完成，终态。
- `cancelled`：HR 取消，终态。

## AI 对话接口

### HR 发送 AI 问题

`POST /api/hr/ai/chat`

请求体：

```json
{
  "question": "有哪些候选人会 Go？"
}
```

响应：

```json
{
  "answer": "找到 2 位相关候选人..."
}
```

说明：

- AI 接口仅 HR 可用。
- 后端会先根据 HR ID 查询该 HR 名下真实业务数据。
- 查询范围包括岗位、投递、候选人资料、面试记录。
- 后端整理上下文后通过 Eino 调用大模型回答。
- AI 不直接操作数据库。
- 对话问题和回答会保存到 MySQL。

### HR 查看 AI 对话历史

`GET /api/hr/ai/history`

响应示例：

```json
{
  "messages": [
    {
      "id": 1,
      "hr_id": 1,
      "role": "user",
      "content": "有哪些候选人会 Go？",
      "created_at": "2026-05-11 10:00:00"
    },
    {
      "id": 2,
      "hr_id": 1,
      "role": "assistant",
      "content": "找到 2 位候选人...",
      "created_at": "2026-05-11 10:00:01"
    }
  ]
}
```
