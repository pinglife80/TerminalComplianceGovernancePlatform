package com.tcgp.controlplane.security.apikey;

import java.util.List;

/** 创建机器 API Key 请求：限定名称与角色 scope，租户/区域由当前身份上下文强制绑定。 */
public record ApiKeyCreateRequest(String name, List<String> roles) {}
