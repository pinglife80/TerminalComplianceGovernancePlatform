package com.tcgp.controlplane.node;

import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Configuration;

/** 启用节点治理配置属性（FR-GOV-04、系统设计 §5.11/§8.1）。 */
@Configuration
@EnableConfigurationProperties(NodeProperties.class)
public class NodeConfiguration {}
