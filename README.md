# Gmail Forwarder Backend

基于Go语言的邮件自动分发系统后端服务

## 技术栈

- **语言**: Go 1.21+
- **框架**: Gin Web Framework
- **数据库**: MySQL 8.x + GORM
- **邮件协议**: IMAP + SMTP + Gmail API
- **认证**: OAuth2 + JWT
- **部署**: Docker + Kubernetes

## 项目结构

```
gmail-forwarder-backend/
├── cmd/                    # 应用程序入口
│   ├── server/            # HTTP服务器
│   └── worker/            # 后台任务处理器
├── internal/              # 内部包
│   ├── api/              # API路由和处理器
│   ├── config/           # 配置管理
│   ├── db/               # 数据库连接和迁移
│   ├── models/           # 数据模型
│   ├── services/         # 业务逻辑服务
│   └── utils/            # 工具函数
├── pkg/                   # 可复用的包
│   ├── gmail/            # Gmail API客户端
│   ├── parser/           # 邮件解析器
│   └── forwarder/        # 邮件转发器
├── configs/               # 配置文件
├── deployments/           # 部署配置
│   ├── docker/           # Docker配置
│   └── k8s/              # Kubernetes配置
├── scripts/               # 构建和部署脚本
├── docs/                  # API文档
├── .env.example          # 环境变量模板
├── Dockerfile            # Docker构建文件
├── Makefile              # 构建任务
├── go.mod                # Go模块定义
└── go.sum                # Go模块校验
```

## 核心功能

- 邮件自动拉取 (IMAP IDLE)
- 智能关键字解析
- 转发对象管理
- 自动邮件转发 (SMTP/Gmail API)
- RESTful API
- JWT认证
- 系统监控和日志

## 快速开始

```bash
# 安装依赖
go mod download

# 运行开发环境
make dev

# 构建项目
make build

# 运行测试
make test
```

## 环境变量

参考 `.env.example` 文件配置以下环境变量：

- `GMAIL_CLIENT_ID`: Gmail OAuth2 客户端ID
- `GMAIL_CLIENT_SECRET`: Gmail OAuth2 客户端密钥
- `DB_DSN`: MySQL数据库连接字符串
- `JWT_SECRET`: JWT签名密钥
- `SERVER_PORT`: 服务器端口

## API文档

启动服务后访问 `http://localhost:8080/swagger/index.html` 查看API文档。

## 部署

### Docker

```bash
docker build -t gmail-forwarder-backend .
docker run -p 8080:8080 gmail-forwarder-backend
```

### Kubernetes

```bash
kubectl apply -f deployments/k8s/
```

## 许可证

MIT License