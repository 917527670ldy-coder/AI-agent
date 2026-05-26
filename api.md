# API 接口说明

本文档描述 `web-gin-service` 暴露的 HTTP 接口。

## 通用约定

- Base URL：`http://127.0.0.1:8080`
- 需要登录的接口请携带请求头：

```text
Authorization: Bearer <JWT_TOKEN>
```

- 角色权限：
- `/api/hr/**` 仅 `hr` 角色可访问
- `/api/candidate/**` 仅 `candidate` 角色可访问
- `/api/jobs`、`/api/jobs/:id` 为公开接口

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

说明：`role` 仅支持 `hr` 或 `candidate`。

响应示例：

```json
{
  "message": "register success",
  "user_id": 1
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

### 获取当前用户

`GET /api/auth/profile`

响应示例：

```json
{
  "id": 1,
  "username": "hr001",
  "role": "hr"
}
```

## 岗位接口

### 公开岗位列表

`GET /api/jobs`

说明：仅返回 `open` 状态岗位。

### 公开岗位详情

`GET /api/jobs/:id`

说明：仅允许查看 `open` 状态岗位。

### HR 创建岗位

`POST /api/hr/jobs`

请求体：

```json
{
  "title": "Go 后端实习生",
  "description": "参与招聘系统后端开发",
  "requirements": "熟悉 Go / MySQL",
  "location": "武汉",
  "salary": "8k-12k"
}
```

### HR 查询我的岗位

`GET /api/hr/jobs`

### HR 更新岗位

`PUT /api/hr/jobs/:id`

请求体：

```json
{
  "title": "Go 后端实习生",
  "description": "参与招聘系统后端开发",
  "requirements": "熟悉 Go / MySQL",
  "location": "武汉",
  "salary": "8k-12k",
  "status": "open"
}
```

`status` 支持 `open` / `closed`。

### HR 关闭岗位

`DELETE /api/hr/jobs/:id`

说明：逻辑关闭（状态置为 `closed`），非物理删除。

## Dashboard 接口

### HR 首页汇总

`GET /api/hr/summary`

响应示例：

```json
{
  "metrics": {
    "jobs_total": 4,
    "jobs_open": 3,
    "applications_total": 16,
    "applications_interview": 5,
    "interviews_pending": 3
  }
}
```

### 候选人首页汇总

`GET /api/candidate/summary`

响应示例：

```json
{
  "metrics": {
    "open_jobs": 8,
    "applications_total": 3,
    "interviews_pending": 1,
    "profile_completeness": 87,
    "resume_uploaded": true,
    "applications_in_interview": 1
  }
}
```

## 候选人资料与简历

### 获取候选人资料

`GET /api/candidate/profile`

### 保存候选人资料

`PUT /api/candidate/profile`

请求体：

```json
{
  "real_name": "张三",
  "phone": "13800000000",
  "email": "zhangsan@example.com",
  "school": "中国地质大学",
  "education": "本科",
  "skills": "Go,Gin,MySQL",
  "project_experience": "做过招聘系统项目"
}
```

### 上传简历

`POST /api/candidate/resume`

- 请求类型：`multipart/form-data`
- 字段：`resume`（文件）
- 限制：
- 仅支持 `.pdf` / `.doc` / `.docx`
- 最大 `10MB`
- 后端会校验后缀和文件头

响应示例：

```json
{
  "message": "upload resume success",
  "resume_id": 12,
  "file_name": "resume.pdf"
}
```

### 获取最新简历信息

`GET /api/candidate/resume`

### 获取最新简历预览链接

`GET /api/candidate/resume/preview`

响应示例：

```json
{
  "preview_url": "https://...",
  "file_name": "resume.pdf",
  "file_type": ".pdf",
  "expires_in": 600
}
```

### 代理预览最新简历文件流

`GET /api/candidate/resume/preview/file`

说明：Web 代理 OSS 文件流，减少浏览器对附件处理差异。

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

- 岗位必须是 `open`
- 候选人资料必须完整：`real_name`、`phone`、`school`、`education`、`skills`、`project_experience`
- 必须已上传简历
- 同一候选人不能重复投递同一岗位

### 候选人查看我的投递

`GET /api/candidate/applications`

### HR 查看投递列表

`GET /api/hr/applications`

可选查询参数：

- `keyword`：候选人/岗位相关模糊搜索
- `status`：按投递状态过滤
- `education`：按学历过滤
- `job_id`：按岗位 ID 过滤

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

状态枚举：`submitted` / `viewed` / `interview` / `rejected`

状态流转约束：

- `submitted -> viewed/interview/rejected`
- `viewed -> interview/rejected`
- `interview -> rejected`
- `rejected` 为终态
- 若该投递已生成面试记录，不能再改回 `viewed`

### HR 获取投递简历下载链接

`GET /api/hr/applications/:id/resume-url`

### HR 代理预览投递简历文件流

`GET /api/hr/applications/:id/resume-preview`

## 面试接口

### HR 创建面试

`POST /api/hr/interviews`

请求体：

```json
{
  "application_id": 1,
  "interview_time": "2026-05-26 14:30",
  "mode": "offline",
  "location": "会议室 A",
  "note": "请准备项目介绍"
}
```

说明：

- `mode` 仅支持 `online` / `offline`
- `interview_time` 支持 `RFC3339` 或 `2006-01-02 15:04`
- 创建面试后，投递状态会自动更新为 `interview`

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

HR 常用状态：`scheduled` / `done` / `cancelled`

### 候选人查看面试列表

`GET /api/candidate/interviews`

### 候选人接受/拒绝面试

`PUT /api/candidate/interviews/:id/status`

请求体：

```json
{
  "status": "accepted"
}
```

候选人仅允许：`accepted` / `rejected`。

面试状态说明：

- `scheduled`：已安排，待候选人确认
- `accepted`：候选人已接受
- `rejected`：候选人已拒绝（终态）
- `done`：HR 标记完成（终态）
- `cancelled`：HR 取消（终态）

## AI 接口（HR）

### 发起 AI 对话

`POST /api/hr/ai/chat`

请求体：

```json
{
  "question": "有哪些候选人更匹配 Go 后端岗位？"
}
```

响应示例：

```json
{
  "answer": "..."
}
```

### 查询 AI 历史消息

`GET /api/hr/ai/history`

响应示例：

```json
{
  "messages": [
    {
      "id": 1,
      "hr_id": 1,
      "role": "user",
      "content": "有哪些候选人更匹配 Go 后端岗位？",
      "created_at": "2026-05-26 10:00:00"
    }
  ]
}
```
