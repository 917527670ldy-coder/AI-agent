# 数据库设计说明

本项目使用 MySQL 保存账号、岗位、候选人资料、简历元信息、投递记录、面试记录和 AI 对话历史。简历文件本体不存 MySQL，只存放到私有 OSS Bucket。

代码中使用 GORM 自动迁移表结构，下面是对应的逻辑表设计。

## users

存放 HR 和候选人的登录账号。

```sql
CREATE TABLE users (
    id BIGINT PRIMARY KEY AUTO_INCREMENT COMMENT '用户ID',
    username VARCHAR(64) NOT NULL UNIQUE COMMENT '登录用户名',
    password_hash VARCHAR(255) NOT NULL COMMENT '加密后的密码',
    role VARCHAR(32) NOT NULL COMMENT '用户角色：hr 或 candidate',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间'
) COMMENT='用户账号表';
```

说明：

- `username` 唯一。
- `password_hash` 保存 bcrypt 加密后的密码。
- `role` 用于区分 HR 和候选人。

## jobs

存放 HR 发布的招聘岗位。

```sql
CREATE TABLE jobs (
    id BIGINT PRIMARY KEY AUTO_INCREMENT COMMENT '岗位ID',
    hr_id BIGINT NOT NULL COMMENT '发布岗位的HR用户ID',
    title VARCHAR(100) NOT NULL COMMENT '岗位名称',
    description TEXT NOT NULL COMMENT '岗位描述',
    requirements TEXT NOT NULL COMMENT '岗位要求',
    location VARCHAR(100) NOT NULL DEFAULT '' COMMENT '工作地点',
    salary VARCHAR(100) NOT NULL DEFAULT '' COMMENT '薪资范围',
    status VARCHAR(32) NOT NULL DEFAULT 'open' COMMENT '岗位状态：open/closed',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    INDEX idx_jobs_hr_id (hr_id),
    INDEX idx_jobs_status (status)
) COMMENT='招聘岗位表';
```

说明：

- `open` 表示招聘中。
- `closed` 表示已下架。
- 下架岗位不会物理删除。

## candidate_profiles

存放候选人的结构化个人资料。

```sql
CREATE TABLE candidate_profiles (
    id BIGINT PRIMARY KEY AUTO_INCREMENT COMMENT '资料ID',
    user_id BIGINT NOT NULL UNIQUE COMMENT '候选人用户ID',
    real_name VARCHAR(64) NOT NULL DEFAULT '' COMMENT '真实姓名',
    phone VARCHAR(32) NOT NULL DEFAULT '' COMMENT '手机号',
    email VARCHAR(128) NOT NULL DEFAULT '' COMMENT '邮箱',
    school VARCHAR(128) NOT NULL DEFAULT '' COMMENT '学校',
    education VARCHAR(64) NOT NULL DEFAULT '' COMMENT '学历',
    skills TEXT NOT NULL COMMENT '核心技能',
    project_experience TEXT NOT NULL COMMENT '项目经历',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    INDEX idx_candidate_profiles_user_id (user_id)
) COMMENT='候选人资料表';
```

说明：

- 投递前要求至少填写姓名、手机号、核心技能。
- 这些结构化字段会参与 HR 筛选和 AI 查询。

## resumes

存放候选人简历文件的 OSS 元信息。

```sql
CREATE TABLE resumes (
    id BIGINT PRIMARY KEY AUTO_INCREMENT COMMENT '简历ID',
    user_id BIGINT NOT NULL COMMENT '候选人用户ID',
    object_key VARCHAR(255) NOT NULL COMMENT 'OSS 对象路径',
    file_name VARCHAR(255) NOT NULL COMMENT '原始文件名',
    file_type VARCHAR(32) NOT NULL COMMENT '文件类型',
    file_size BIGINT NOT NULL DEFAULT 0 COMMENT '文件大小',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '上传时间',
    INDEX idx_resumes_user_id (user_id)
) COMMENT='简历文件表';
```

说明：

- `object_key` 是文件在 OSS Bucket 中的路径。
- 文件本体不进入 MySQL。
- 支持 PDF、DOC、DOCX。
- 最新一份简历会作为投递关联简历。

## applications

存放候选人的岗位投递记录。

```sql
CREATE TABLE applications (
    id BIGINT PRIMARY KEY AUTO_INCREMENT COMMENT '投递ID',
    job_id BIGINT NOT NULL COMMENT '岗位ID',
    candidate_id BIGINT NOT NULL COMMENT '候选人用户ID',
    resume_id BIGINT NULL COMMENT '投递时关联的简历ID',
    status VARCHAR(32) NOT NULL DEFAULT 'submitted' COMMENT '投递状态',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '投递时间',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    UNIQUE KEY uk_applications_job_candidate (job_id, candidate_id),
    INDEX idx_applications_job_id (job_id),
    INDEX idx_applications_candidate_id (candidate_id),
    INDEX idx_applications_status (status)
) COMMENT='岗位投递表';
```

状态说明：

- `submitted`：已投递。
- `viewed`：HR 已查看。
- `interview`：进入面试。
- `rejected`：不合适。

约束说明：

- 同一候选人不能重复投递同一岗位。
- 投递时会关联当前最新简历。

## interviews

存放 HR 给候选人安排的面试记录。

```sql
CREATE TABLE interviews (
    id BIGINT PRIMARY KEY AUTO_INCREMENT COMMENT '面试ID',
    application_id BIGINT NOT NULL COMMENT '投递ID',
    job_id BIGINT NOT NULL COMMENT '岗位ID',
    hr_id BIGINT NOT NULL COMMENT 'HR用户ID',
    candidate_id BIGINT NOT NULL COMMENT '候选人用户ID',
    interview_time DATETIME NOT NULL COMMENT '面试时间',
    mode VARCHAR(32) NOT NULL DEFAULT 'online' COMMENT '面试方式：online/offline',
    location VARCHAR(255) NOT NULL DEFAULT '' COMMENT '会议链接或线下地点',
    note TEXT NOT NULL COMMENT '面试备注',
    status VARCHAR(32) NOT NULL DEFAULT 'scheduled' COMMENT '面试状态',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    INDEX idx_interviews_hr_id (hr_id),
    INDEX idx_interviews_candidate_id (candidate_id),
    INDEX idx_interviews_application_id (application_id),
    INDEX idx_interviews_status (status)
) COMMENT='面试安排表';
```

状态说明：

- `scheduled`：HR 已安排，等待候选人确认。
- `accepted`：候选人已接受。
- `rejected`：候选人已拒绝，终态。
- `done`：HR 标记完成，终态。
- `cancelled`：HR 取消，终态。

## ai_chat_messages

存放 HR 与 AI Agent 的对话历史。

```sql
CREATE TABLE ai_chat_messages (
    id BIGINT PRIMARY KEY AUTO_INCREMENT COMMENT '消息ID',
    hr_id BIGINT NOT NULL COMMENT 'HR用户ID',
    role VARCHAR(32) NOT NULL COMMENT '角色：user/assistant',
    content TEXT NOT NULL COMMENT '消息内容',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_ai_chat_messages_hr_id (hr_id),
    INDEX idx_ai_chat_messages_created_at (created_at)
) COMMENT='AI对话历史表';
```

说明：

- `role = user` 表示 HR 提问。
- `role = assistant` 表示 AI 回答。
- AI 对话只绑定 HR 账号，不对候选人开放。

## 数据关系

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
```

## 数据安全边界

- HR 查询投递时，只能查询自己发布岗位下的投递。
- HR 获取简历链接时，必须先校验投递是否属于自己岗位。
- 候选人只能查看和修改自己的资料、简历、投递、面试。
- AI 查询只读取当前 HR 名下的业务数据。
- AI 不直接执行 SQL，不直接操作数据库。
