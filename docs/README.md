# EK 文档索引

## 企业知识库独立部署

### 客户介绍与演示

- [在线演示](https://ek.syncmind.cn/intro) · [离线 HTML](solutions/EK企业智能知识库产品介绍.html)
- 独立部署解决方案 · [PDF](solutions/EK企业智能知识库独立部署解决方案.pdf) · [Word](solutions/EK企业智能知识库独立部署解决方案.docx) · [Markdown](solutions/ek-independent-deployment.md)
- [返修受理规范（演示资料）](solutions/返修受理规范（演示资料）.docx)

### 内部需求与讨论

- [独立部署标准版开发计划与排期](design/ek-independent-deployment-plan.md)
- [知识库访问权限交互原型（本地 HTML）](design/ek-kb-permissions.html)
- [独立部署标准版开发需求与验收标准](design/ek-independent-deployment-requirements.md)
- [企业知识库的几点思考](design/enterprise-knowledge-base-thoughts.md)
- [企业知识服务的收费方向](design/enterprise-knowledge-service-opportunities.md)

## 使用与开发指南

产品使用、部署、API 和开发指南统一维护在 [website-docs](../website-docs/README.md)。

- [常见问题与升级排障](../website-docs/01-getting-started/05-troubleshooting.md)
- [API 参考](../website-docs/04-api/01-api-overview.md)
- [开发指南](../website-docs/06-development/01-dev-guide.md)
- [迁移对应表与剩余依赖](../website-docs/MIGRATION.md)

## 工程资源

- `docs.go`、`swagger.json`、`swagger.yaml` 与契约测试：参与后端编译和测试，生成物仍由 `make docs` 更新。
- `LITE.md`：Lite 发布包复制为离线 README。
- `images/`、`assets/`：README、Helm 等仍使用的图片资源。
- `poc/docker-sandbox/`：独立 Go 实验模块，保留源码和运行说明，不作为当前产品指南。

这些资源尚有编译、发布或历史实验用途，不能直接整目录删除。
