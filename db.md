# 数据库设计说明（MySQL）

项目使用 MySQL 持久化业务数据，GORM 自动迁移表结构。简历文件本体存储在阿里云 OSS，数据库只保存元信息。

对应迁移入口：`logic-grpc-service/internal/db/mysql.go`

## 1. 表清单

- `users`：用户账号（HR / Candidate）
- `jobs`：岗位信息
- `candidate_profiles`：候选人结构化资料
- `resumes`：简历元信息（OSS object key）
- `applications`：投递记录
- `interviews`：面试记录
- `ai_chat_messages`：AI 聊天历史
- `rag_indices`：RAG 索引（文本块 + 向量）

## 2. 各表说明

### 2.1 users

用途：登录与权限身份。

关键字段：
- `id` BIGINT PK
- `username` VARCHAR(64) 唯一
- `password_hash` VARCHAR(255)
- `role` VARCHAR(32)（`hr` / `candidate`）
- `created_at` / `updated_at`

关键索引：
- `unique index username`

### 2.2 jobs

用途：HR 发布岗位。

关键字段：
- `id` BIGINT PK
- `hr_id` BIGINT（岗位归属 HR）
- `title` VARCHAR(100)
- `description` TEXT
- `requirements` TEXT
- `location` VARCHAR(100)
- `salary` VARCHAR(100)
- `status` VARCHAR(32)（`open` / `closed`）
- `created_at` / `updated_at`

关键索引：
- `index hr_id`
- `index status`

### 2.3 candidate_profiles

用途：候选人资料（用于筛选、展示、AI 上下文）。

关键字段：
- `id` BIGINT PK
- `user_id` BIGINT（唯一，1:1 对应候选人账号）
- `real_name` / `phone` / `email`
- `school` / `education`
- `skills` TEXT
- `project_experience` TEXT
- `created_at` / `updated_at`

关键索引：
- `unique index user_id`

### 2.4 resumes

用途：简历元信息，不存文件本体。

关键字段：
- `id` BIGINT PK
- `user_id` BIGINT（候选人）
- `object_key` VARCHAR(255)（OSS 路径）
- `file_name` VARCHAR(255)
- `file_type` VARCHAR(32)
- `file_size` BIGINT
- `created_at`

关键索引：
- `index user_id`

### 2.5 applications

用途：候选人投递岗位记录。

关键字段：
- `id` BIGINT PK
- `job_id` BIGINT
- `candidate_id` BIGINT
- `resume_id` BIGINT（投递时关联简历）
- `status` VARCHAR(32)
  - `submitted` / `viewed` / `interview` / `rejected`
- `created_at` / `updated_at`

关键索引：
- `unique index uk_applications_job_candidate(job_id, candidate_id)`（防重复投递）
- `index job_id`
- `index candidate_id`

### 2.6 interviews

用途：面试安排与状态流转。

关键字段：
- `id` BIGINT PK
- `application_id` BIGINT
- `job_id` BIGINT
- `hr_id` BIGINT
- `candidate_id` BIGINT
- `interview_time` DATETIME
- `mode` VARCHAR(32)（`online` / `offline`）
- `location` VARCHAR(255)
- `note` TEXT
- `status` VARCHAR(32)
  - `scheduled` / `accepted` / `rejected` / `done` / `cancelled`
- `created_at` / `updated_at`

关键索引：
- `index application_id`
- `index job_id`
- `index hr_id`
- `index candidate_id`

### 2.7 ai_chat_messages

用途：HR 与 AI 的问答历史。

关键字段：
- `id` BIGINT PK
- `hr_id` BIGINT
- `role` VARCHAR(32)（`user` / `assistant`）
- `content` TEXT
- `created_at`

关键索引：
- `index hr_id`

### 2.8 rag_indices

用途：RAG 检索索引表，存“语料切块 + 向量”。

关键字段：
- `id` BIGINT PK
- `hr_id` BIGINT
- `source_version` VARCHAR(128)（索引版本）
- `application_id` / `job_id` / `candidate_id` / `resume_id`
- `doc_text` LONGTEXT（检索文本块）
- `embedding_json` LONGTEXT（向量 JSON）
- `created_at` / `updated_at`

关键索引：
- `index hr_id`
- `index source_version`
- `index application_id`
- `index job_id`
- `index candidate_id`
- `index resume_id`

说明：
- `rag_indices` 不是聊天记录库。
- 版本未变化时复用索引；版本变化时重建索引。

## 3. 关系图（逻辑）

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

## 4. 业务约束摘要

- 同一候选人不可重复投递同一岗位（唯一索引保证）。
- 候选人仅可访问自己的资料/简历/投递/面试。
- HR 仅可访问自己岗位范围内的投递、简历、面试数据。
- 简历文件不落 MySQL，仅保留 OSS 元信息与访问控制。
- AI 查询范围绑定当前 HR 管理范围数据。
