# API 接口说明

本文档记录前端可访问的 HTTP 接口（`web-gin-service`）。
前端只访问 Web 网关，网关再通过 gRPC 调用 `logic-grpc-service`。

## 1. 通用约定

- Base URL（本地）：`http://127.0.0.1:8080`
- 需要登录的接口必须携带：

```text
Authorization: Bearer <JWT_TOKEN>
```

- 角色权限：
- `/api/hr/**` 仅 HR 可访问
- `/api/candidate/**` 仅 Candidate 可访问
- `/api/jobs`、`/api/jobs/:id` 为公开接口

- 常见错误返回：

```json
{ "error": "错误信息" }
```

## 2. 认证接口

### 2.1 注册

- `POST /api/auth/register`

请求体：

```json
{
  "username": "hr001",
  "password": "123456",
  "role": "hr"
}
```

`role` 可选：`hr` / `candidate`

响应示例：

```json
{
  "message": "register success",
  "user_id": 1
}
```

### 2.2 登录

- `POST /api/auth/login`

请求体：

```json
{
  "username": "hr001",
  "password": "123456"
}
```

响应示例：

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

### 2.3 当前用户信息

- `GET /api/auth/profile`

响应示例：

```json
{
  "id": 1,
  "username": "hr001",
  "role": "hr"
}
```

### 2.4 用户登出

- `POST /api/auth/logout`

说明：将当前 JWT 加入黑名单，Token 立即失效。登出后即使 Token 未过期也无法继续使用。

响应示例：

```json
{
  "message": "logout success"
}
```

## 3. Dashboard 概览

### 3.1 HR 概览

- `GET /api/hr/summary`

响应示例：

```json
{
  "metrics": {
    "jobs_total": 8,
    "jobs_open": 5,
    "applications_total": 20,
    "applications_interview": 6,
    "interviews_pending": 3
  }
}
```

### 3.2 Candidate 概览

- `GET /api/candidate/summary`

响应示例：

```json
{
  "metrics": {
    "open_jobs": 12,
    "applications_total": 3,
    "interviews_pending": 1,
    "profile_completeness": 87,
    "resume_uploaded": true,
    "applications_in_interview": 1
  }
}
```

## 4. 岗位接口

### 4.1 公开岗位列表

- `GET /api/jobs`

响应：`{ "jobs": [...] }`

### 4.2 公开岗位详情

- `GET /api/jobs/:id`

响应：`{ "job": {...} }`

### 4.3 HR 发布岗位

- `POST /api/hr/jobs`

请求体：

```json
{
  "title": "Go 后端开发",
  "description": "负责招聘系统后端开发",
  "requirements": "熟悉 Go/Gin/MySQL",
  "location": "武汉",
  "salary": "15k-25k"
}
```

响应示例：

```json
{
  "message": "create job success",
  "id": 1001
}
```

### 4.4 HR 岗位列表

- `GET /api/hr/jobs`

响应：`{ "jobs": [...] }`

### 4.5 HR 更新岗位

- `PUT /api/hr/jobs/:id`

请求体：

```json
{
  "title": "Go 后端开发",
  "description": "更新后的描述",
  "requirements": "熟悉 Go/gRPC",
  "location": "武汉",
  "salary": "18k-28k",
  "status": "open"
}
```

`status`：`open` / `closed`

响应：`{ "message": "update job success" }`

### 4.6 HR 下线岗位

- `DELETE /api/hr/jobs/:id`

响应：`{ "message": "close job success" }`

## 5. 候选人资料与简历

### 5.1 获取候选人资料

- `GET /api/candidate/profile`

响应：`{ "profile": {...} }`

### 5.2 保存候选人资料

- `PUT /api/candidate/profile`

请求体：

```json
{
  "real_name": "李同学",
  "phone": "13800000000",
  "email": "me@example.com",
  "school": "中国地质大学（武汉）",
  "education": "本科",
  "skills": "Go,Gin,MySQL",
  "project_experience": "做过招聘系统"
}
```

响应：`{ "message": "save profile success" }`

### 5.3 上传简历

- `POST /api/candidate/resume`
- Content-Type: `multipart/form-data`
- 字段：`resume`（文件）

限制：
- 格式：`.pdf` / `.doc` / `.docx`
- 大小：不超过 10MB

响应示例：

```json
{
  "message": "upload resume success",
  "resume_id": 13,
  "file_name": "张伟_简历.docx"
}
```

### 5.4 获取最新简历元信息

- `GET /api/candidate/resume`

响应示例：

```json
{
  "exists": true,
  "resume": {
    "id": 13,
    "user_id": 7,
    "file_name": "张伟_简历.docx",
    "file_type": ".docx",
    "file_size": 38299,
    "created_at": "2026-05-26 15:20:00"
  }
}
```

### 5.5 获取简历预览 URL

- `GET /api/candidate/resume/preview`

响应示例：

```json
{
  "preview_url": "https://...",
  "file_name": "resume.pdf",
  "file_type": ".pdf",
  "expires_in": 600
}
```

### 5.6 代理流预览（推荐前端使用）

- `GET /api/candidate/resume/preview/file`

说明：Web 网关代理读取 OSS 签名链接，统一不同浏览器下的预览行为。

## 6. 投递接口

### 6.1 候选人投递岗位

- `POST /api/candidate/applications`

请求体：

```json
{
  "job_id": 1001
}
```

响应：`{ "message": "apply job success" }`

### 6.2 候选人查看我的投递

- `GET /api/candidate/applications`

响应：`{ "applications": [...] }`

### 6.3 HR 查看投递列表

- `GET /api/hr/applications`

可选 Query：
- `keyword`（姓名/技能/学校/岗位等模糊搜索）
- `status`（投递状态）
- `education`（学历）
- `job_id`（岗位 ID）

示例：

```text
GET /api/hr/applications?keyword=Go&status=submitted&education=本科
```

响应：`{ "applications": [...] }`

### 6.4 HR 更新投递状态

- `PUT /api/hr/applications/:id/status`

请求体：

```json
{
  "status": "viewed"
}
```

可选状态：`submitted` / `viewed` / `interview` / `rejected`

响应：`{ "message": "update application status success" }`

### 6.5 HR 获取投递简历下载 URL

- `GET /api/hr/applications/:id/resume-url`

响应示例：

```json
{
  "download_url": "https://...",
  "file_name": "resume.pdf",
  "expires_in": 600
}
```

### 6.6 HR 代理流预览简历

- `GET /api/hr/applications/:id/resume-preview`

说明：通过网关代理签名 URL 返回文件流，适用于内嵌预览。

## 7. 面试接口

### 7.1 HR 创建面试

- `POST /api/hr/interviews`

请求体：

```json
{
  "application_id": 1,
  "interview_time": "2026-05-30 14:30",
  "mode": "online",
  "location": "腾讯会议 123456",
  "note": "请准备项目介绍"
}
```

响应：

```json
{
  "message": "create interview success",
  "id": 2001
}
```

### 7.2 HR 面试列表

- `GET /api/hr/interviews`

响应：`{ "interviews": [...] }`

### 7.3 Candidate 面试列表

- `GET /api/candidate/interviews`

响应：`{ "interviews": [...] }`

### 7.4 HR 更新面试状态

- `PUT /api/hr/interviews/:id/status`

请求体：

```json
{ "status": "done" }
```

### 7.5 Candidate 接受/拒绝面试

- `PUT /api/candidate/interviews/:id/status`

请求体：

```json
{ "status": "accepted" }
```

说明：Candidate 仅允许 `accepted` / `rejected`。

## 8. AI 助手接口（HR）

### 8.1 发送问题

- `POST /api/hr/ai/chat`

请求体：

```json
{
  "question": "张伟适合什么岗位？"
}
```

响应示例：

```json
{
  "answer": "根据候选人简历与当前岗位要求，张伟更适合..."
}
```

### 8.2 查看历史记录

- `GET /api/hr/ai/history`

响应示例：

```json
{
  "messages": [
    {
      "id": 1,
      "hr_id": 5,
      "role": "user",
      "content": "张伟适合什么岗位？",
      "created_at": "2026-05-26 15:27:13"
    },
    {
      "id": 2,
      "hr_id": 5,
      "role": "assistant",
      "content": "根据简历证据...",
      "created_at": "2026-05-26 15:27:14"
    }
  ]
}
```

## 9. 备注

- gRPC 错误会被网关统一转换为 HTTP 错误。
- AI 问答默认只在 HR 角色下开放。
- 实际字段以 protobuf 与后端返回为准。
