## 变更说明

- 用户可观察的行为变化
- 实现归属仓库与关联的跨仓提交或运行时版本（纯本仓改动可填无）
- 旧版或缺失运行时下的兼容与降级表现（不涉及运行时可填不适用）

## 模型与 Agent 申报

<!-- 请逐行填写参与代码编写的实际模型和 Agent。模型格式为 model: 提供方/模型名称，Agent 格式为 agent: 名称。 -->

## 验证记录

- 已通过的测试命令与实测运行时版本
- 尚未覆盖的真机或硬件组合（请标明「待验证」及影响范围）

## 合并前核对

- [ ] 改动归属清晰，跨仓实现已按职责拆分并附上游源码或提交依据
- [ ] 涉及默认值、配置迁移或插件行为时，已附上[已有用户升级兼容性](https://github.com/Nwflower/Reims-Go/blob/main/docs/pr-review-guidelines.md#已有用户升级兼容性)验证记录
- [ ] `node scripts/debug/check.mjs`、`node scripts/changelog.mjs check` 与 `node scripts/test.mjs ci` 通过
- [ ] 面向用户或集成方的变化已写入 `changes/<slug>.json`（纯内部重构无需添加）
