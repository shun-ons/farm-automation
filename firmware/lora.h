#ifndef LORA_H
#define LORA_H

#include <stddef.h>
#include <stdint.h>

// 0x00～0x05。暗号キーのレジスタは読み出さない。
constexpr size_t LORA_CONFIG_REGISTER_COUNT = 6;

// 設定モードに留まる診断用API。通常送受信の初期化とは別。
bool lora_check_init();
bool lora_aux_is_ready();
// 成功時だけregistersへコピーする。給電直後のver.1互換形式を対象とする。
bool lora_read_config(uint8_t *registers, size_t capacity);
// 0x08(製品バージョン)と0x09(拡張設定)の読み出し。成功時だけ2バイトをコピー。
bool lora_read_device_info(uint8_t *registers, size_t capacity);
// 明示操作専用。不揮発設定と初期疎通用キーを書き込み、応答と設定読戻しを検査する。
// falseでも一部設定が書き換わっている場合がある。自動再試行しない。
bool lora_apply_field_config();

#endif
