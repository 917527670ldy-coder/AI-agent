# 数据库设计说明

项目使用 MySQL，GORM 在启动时自动迁移以下表结构（见 `logic-grpc-service/internal/db/mysql.go`）。

## 表清单

- `users`
- `jobs`
- `candidate_profiles`
- `resumes`
- `applications`
- `interviews`
- `ai_chat_messages`
- `rag_indices`

## users

用户账号表（HR / Candidate）。

```sql
CREATE TABLE users (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  username VARCHAR(64) NOT NULL UNIQUE,
  password_hash VARCHAR(255) NOT NULL,
  role VARCHAR(32) NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);
```

说明：

- `username` 唯一
- `password_hash` 存储 bcrypt 后结果
- `role`：`hr` 或 `candidate`

## jobs

岗位表。

```sql
CREATE TABLE jobs (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  hr_id BIGINT NOT NULL,
  title VARCHAR(100) NOT NULL,
  description TEXT NOT NULL,
  requirements TEXT NOT NULL,
  location VARCHAR(100) NOT NULL DEFAULT '',
  salary VARCHAR(100) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT 'open',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  INDEX idx_jobs_hr_id (hr_id),
  INDEX idx_jobs_status (status)
);
```

状态：`open` / `closed`。

## candidate_profiles

候选人结构化资料。

```sql
CREATE TABLE candidate_profiles (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NOT NULL UNIQUE,
  real_name VARCHAR(64) NOT NULL DEFAULT '',
  phone VARCHAR(32) NOT NULL DEFAULT '',
  email VARCHAR(128) NOT NULL DEFAULT '',
  school VARCHAR(128) NOT NULL DEFAULT '',
  education VARCHAR(64) NOT NULL DEFAULT '',
  skills TEXT NOT NULL,
  project_experience TEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  INDEX idx_candidate_profiles_user_id (user_id)
);
```

## resumes

简历元信息表（文件本体在 OSS）。

```sql
CREATE TABLE resumes (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NOT NULL,
  object_key VARCHAR(255) NOT NULL,
  file_name VARCHAR(255) NOT NULL,
  file_type VARCHAR(32) NOT NULL,
  file_size BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_resumes_user_id (user_id)
);
```

说明：

- `object_key` 为 OSS 对象路径
- 系统取“最新一份简历”参与投递与预览

## applications

岗位投递记录。

```sql
CREATE TABLE applications (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  job_id BIGINT NOT NULL,
  candidate_id BIGINT NOT NULL,
  resume_id BIGINT,
  status VARCHAR(32) NOT NULL DEFAULT 'submitted',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_applications_job_candidate (job_id, candidate_id),
  INDEX idx_applications_job_id (job_id),
  INDEX idx_applications_candidate_id (candidate_id),
  INDEX idx_applications_status (status)
);
```

状态：`submitted` / `viewed` / `interview` / `rejected`。

## interviews

面试安排记录。

```sql
CREATE TABLE interviews (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  application_id BIGINT NOT NULL,
  job_id BIGINT NOT NULL,
  hr_id BIGINT NOT NULL,
  candidate_id BIGINT NOT NULL,
  interview_time DATETIME NOT NULL,
  mode VARCHAR(32) NOT NULL DEFAULT 'online',
  location VARCHAR(255) NOT NULL DEFAULT '',
  note TEXT NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT 'scheduled',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  INDEX idx_interviews_hr_id (hr_id),
  INDEX idx_interviews_candidate_id (candidate_id),
  INDEX idx_interviews_application_id (application_id),
  INDEX idx_interviews_status (status)
);
```

状态：`scheduled` / `accepted` / `rejected` / `done` / `cancelled`。

## ai_chat_messages

HR 与 AI 对话历史。

```sql
CREATE TABLE ai_chat_messages (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  hr_id BIGINT NOT NULL,
  role VARCHAR(32) NOT NULL,
  content TEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_ai_chat_messages_hr_id (hr_id),
  INDEX idx_ai_chat_messages_created_at (created_at)
);
```

说明：

- `role`：`user` / `assistant`
- 当前仅 HR 端可写入和读取

## rag_indices

RAG 检索索引表（按 HR 维度管理）。

```sql
CREATE TABLE rag_indices (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  hr_id BIGINT NOT NULL,
  source_version VARCHAR(128) NOT NULL,
  application_id BIGINT NOT NULL,
  job_id BIGINT NOT NULL,
  candidate_id BIGINT NOT NULL,
  resume_id BIGINT NOT NULL,
  doc_text LONGTEXT NOT NULL,
  embedding_json LONGTEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  INDEX idx_rag_indices_hr_id (hr_id),
  INDEX idx_rag_indices_source_version (source_version),
  INDEX idx_rag_indices_application_id (application_id),
  INDEX idx_rag_indices_job_id (job_id),
  INDEX idx_rag_indices_candidate_id (candidate_id),
  INDEX idx_rag_indices_resume_id (resume_id)
);
```

## 关系说明

```text
users(hr) 1 ---- n jobs
users(candidate) 1 ---- 1 candidate_profiles
users(candidate) 1 ---- n resumes
jobs 1 ---- n applications
users(candidate) 1 ---- n applications
resumes 1 ---- n applications
applications 1 ---- n interviews
users(hr) 1 ---- n interviews
users(candidate) 1 ---- n interviews
users(hr) 1 ---- n ai_chat_messages
users(hr) 1 ---- n rag_indices
```

## 数据边界

- HR 只能访问自己岗位相关的投递、面试、简历
- Candidate 只能访问自己的资料、简历、投递、面试
- AI 查询限定在当前 HR 的业务数据范围内
- 简历文件存储于私有 OSS，数据库仅存元数据
