/**
 * 门户业务明细英文词典（NFR-I18N-01、FR-POR-02/03、#306）。
 * key 为页面中稳定的中文源文案；英文翻译分片维护并在本文件汇总，默认中文 locale 直接返回源文案。
 * 术语口径：region=区域、alert=告警、enforcement=处置、policy=策略、compliance result=检测结果、
 * false positive=误报、device=设备、masked=脱敏展示。
 */
import { EN_TEXT_PART_1 } from "./messages-en-part1";
import { EN_TEXT_PART_2 } from "./messages-en-part2";
import { EN_TEXT_PART_3 } from "./messages-en-part3";
import { EN_TEXT_PART_4 } from "./messages-en-part4";
import { EN_TEXT_PART_5 } from "./messages-en-part5";

export const EN_TEXT: Record<string, string> = {
  ...EN_TEXT_PART_1,
  ...EN_TEXT_PART_2,
  ...EN_TEXT_PART_3,
  ...EN_TEXT_PART_4,
  ...EN_TEXT_PART_5,
};
