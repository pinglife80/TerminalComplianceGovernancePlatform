import { Card, Layout, Space, Tag, Typography } from "antd";

const { Header, Content } = Layout;

const modules = [
  "全球态势",
  "区域视图",
  "设备资产",
  "规则与策略",
  "名单",
  "告警与处置",
  "审计与报表",
];

export default function App() {
  return (
    <Layout style={{ minHeight: "100vh" }}>
      <Header style={{ display: "flex", alignItems: "center", gap: 16 }}>
        <Typography.Title level={3} style={{ color: "#fff", margin: 0 }}>
          终端合规治理平台
        </Typography.Title>
        <Tag color="blue">M1 骨架</Tag>
      </Header>
      <Content style={{ padding: 24 }}>
        <Space direction="vertical" size="large" style={{ width: "100%" }}>
          <Card title="当前状态">
            <Typography.Paragraph style={{ marginBottom: 0 }}>
              门户骨架已就绪。当前展示静态导航占位，M1 将接入 BFF 健康检查与区域视图。
            </Typography.Paragraph>
          </Card>
          <Card title="模块占位">
            <Space wrap>
              {modules.map((name) => (
                <Tag key={name}>{name}</Tag>
              ))}
            </Space>
          </Card>
        </Space>
      </Content>
    </Layout>
  );
}
