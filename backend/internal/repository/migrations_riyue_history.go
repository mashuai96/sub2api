package repository

// Historical applied-only rows retained by the published MS.87 / MS.89 database.
// Verified against the production journal and its independently restored full
// backup (b42439e662bfa148ae7fafa84de3e73075fa9a9cefdeee51a7dc33d19e45e7bc).
// These SQL files are no longer embedded. Recognize exact name/checksum pairs
// during read-only checks; never fabricate, replay, delete or rewrite a row.
// A currently embedded file still requires the normal checksum validation.
var retainedRiyueMigrationHistory = map[string]string{
	"154_account_billing_sync_histories.sql":       "786a56ae5f50d2b45bb49852c81341d71e08ee5173a5a64115024ccd8076a6af",
	"154_add_usage_log_account_route_chain.sql":    "c13e64fde1da0001e5afa58129b3197d2a23ff2b1fb29c12b44386665355f8bd",
	"155_chat_messages.sql":                        "0877a24e246131740d133a02778f9eab99a14dfae5fb42d1d24c12aa2d8e98ef",
	"156_chat_message_images.sql":                  "3b0df5e10799b003a1a1e11aa26483d374fd26af057a94a9e589a2facd4e992e",
	"157_account_billing_sync_histories.sql":       "786a56ae5f50d2b45bb49852c81341d71e08ee5173a5a64115024ccd8076a6af",
	"158_upstream_monitor_store.sql":               "eda08bb5a590ddf3bc387d5c12786979d1d6cf58595e735dc899df6de9fdb3c5",
	"159_binance_recharge_orders.sql":              "74a0f07474fbb9ca0e444966d18a555c03c9f6c7966222d6a1a14db07afd918d",
	"160_binance_recharge_usdt_two_decimals.sql":   "941e0f835500485be43f1e1ae7551626b145a5437abdd653c9c2fd555f7d0ad9",
	"161_binance_recharge_usdt_three_decimals.sql": "1e82a3107078d079a258245078acc7d404e7e1ba991736ab2e3c137749945458",
	"162_binance_recharge_transactions.sql":        "970221e7038c3e9b84e21c6219c3e7e7accfd42d1ce79dfc7955f78fa6cf9e67",
	"173_usdt_recharge_orders.sql":                 "88cc78be536a9e19696ffab41e058e7c7372a18cd3d4cb1144e1a7ccbc2e1595",
	"229_enable_openai_long_context_billing.sql":   "e0dfd2dbeb00f4f4f18cdb74e2596718112813db2ddf0c54d2cb9ed675bf4133",
	"234_payment_order_urls_text.sql":              "5947ac73d13ddcf22fb9187172b81c0a169619bdff96afbb8796e888a0fd31f5",
	"235_payment_order_urls_text.sql":              "5947ac73d13ddcf22fb9187172b81c0a169619bdff96afbb8796e888a0fd31f5",
}
