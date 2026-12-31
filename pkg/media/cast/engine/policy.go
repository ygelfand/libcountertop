package engine

import (
	"encoding/json"
	"strconv"
)

const (
	policyFile = "chromium/policies/managed/countertop.json"
	blocked    = 2
)

// policy is what the engine never does: keep a history, reach its own pages, or open windows of its own.
func policy(port int) ([]byte, error) {
	devtools := ":" + strconv.Itoa(port)
	return json.Marshal(map[string]any{
		"SavingBrowserHistoryDisabled": true,
		"SyncDisabled":                 true,
		"BrowserSignin":                0,
		"MetricsReportingEnabled":      false,

		"PasswordManagerEnabled":    false,
		"AutofillAddressEnabled":    false,
		"AutofillCreditCardEnabled": false,
		"PaymentMethodQueryEnabled": false,
		"TranslateEnabled":          false,
		"PrintingEnabled":           false,
		"PromotionsEnabled":         false,

		"DefaultWebUsbGuardSetting":          blocked,
		"DefaultWebHidGuardSetting":          blocked,
		"DefaultWebBluetoothGuardSetting":    blocked,
		"DefaultSerialGuardSetting":          blocked,
		"DefaultFileSystemReadGuardSetting":  blocked,
		"DefaultFileSystemWriteGuardSetting": blocked,
		"ScreenCaptureAllowed":               false,

		"ExtensionInstallBlocklist": []string{"*"},
		"URLBlocklist": []string{
			"file://*",
			"chrome://*",
			"devtools://*",
			"127.0.0.1" + devtools,
			"localhost" + devtools,
		},

		"GenAiDefaultSettings":     blocked,
		"NetworkPredictionOptions": blocked,
	})
}
