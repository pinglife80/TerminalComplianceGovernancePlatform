export interface JourneyIds {
  TENANT_ID: string;
  REGION_ID: string;
  DEVICE_ID_HASH: string;
  RESULT_ID: string;
  COMMAND_ID: string;
  RULE_ID: string;
  EVENT_ID?: string;
  ACTION_ID?: string;
  TRACE_ID?: string;
  AUDIT_RESOURCE?: string;
}

export function journeyIds(): JourneyIds {
  const value = (key: string, required = true) => {
    const result = process.env[`WEB_JOURNEY_${key}`];
    if (required && !result) {
      throw new Error(`真实旅程缺少 ${key}；请由 global setup 运行 make smoke 生成 journey.env`);
    }
    return result;
  };
  return {
    TENANT_ID: value("TENANT_ID")!,
    REGION_ID: value("REGION_ID")!,
    DEVICE_ID_HASH: value("DEVICE_ID_HASH")!,
    RESULT_ID: value("RESULT_ID")!,
    COMMAND_ID: value("COMMAND_ID")!,
    RULE_ID: value("RULE_ID")!,
    EVENT_ID: value("EVENT_ID", false),
    ACTION_ID: value("ACTION_ID", false),
    TRACE_ID: value("TRACE_ID", false),
    AUDIT_RESOURCE: value("AUDIT_RESOURCE", false),
  };
}
