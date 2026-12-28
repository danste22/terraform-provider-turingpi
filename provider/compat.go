package provider

import (
	"context"
	"os"
)

// Thin wrappers keep unit tests calling the same helpers while every
// production path uses BMCClient.

func getPowerStatusEP(endpoint, token string) ([]nodePower, error) {
	return getPowerStatus(context.Background(), bmcAPI(endpoint, token))
}

func setNodePowerEP(endpoint, token string, node int, on bool) error {
	return setNodePower(context.Background(), bmcAPI(endpoint, token), node, on)
}

func resetNodeEP(endpoint, token string, node int) error {
	return resetNode(context.Background(), bmcAPI(endpoint, token), node)
}

func setPowerStateEP(endpoint, token string, node int, state string) error {
	return setPowerState(context.Background(), bmcAPI(endpoint, token), node, state)
}

func setUSBModeEP(endpoint, token string, node, mode int) error {
	return setUSBMode(context.Background(), bmcAPI(endpoint, token), node, mode)
}

func getUSBStatusEP(endpoint, token string) ([]usbState, error) {
	return getUSBStatus(context.Background(), bmcAPI(endpoint, token))
}

func readUART(endpoint, token string, node int, encoding string) (string, error) {
	return readUARTWithClient(context.Background(), bmcAPI(endpoint, token), node, encoding)
}

func writeUARTEP(endpoint, token string, node int, command string) error {
	return writeUART(context.Background(), bmcAPI(endpoint, token), node, command)
}

func rebootBMCEP(endpoint, token string) error {
	return rebootBMC(context.Background(), bmcAPI(endpoint, token))
}

func reloadBMCDaemonEP(endpoint, token string) error {
	return reloadBMCDaemon(context.Background(), bmcAPI(endpoint, token))
}

func resetNetworkEP(endpoint, token string) error {
	return resetNetwork(context.Background(), bmcAPI(endpoint, token))
}

func enableUSBBootEP(endpoint, token string, node int) error {
	return enableUSBBoot(context.Background(), bmcAPI(endpoint, token), node)
}

func clearUSBBootEP(endpoint, token string, node int) error {
	return clearUSBBoot(context.Background(), bmcAPI(endpoint, token), node)
}

func nodeToMSDEP(endpoint, token string, node int) error {
	return nodeToMSD(context.Background(), bmcAPI(endpoint, token), node)
}

func fetchBMCAboutEP(endpoint, token string) (*aboutDocument, error) {
	return fetchBMCAbout(context.Background(), bmcAPI(endpoint, token))
}

func fetchBMCInfoEP(endpoint, token string) (*boardInfoDocument, error) {
	return fetchBMCInfo(context.Background(), bmcAPI(endpoint, token))
}

func initBMCLocalFirmwareUpgradeEP(endpoint, token, filePath string) (string, error) {
	return initBMCLocalFirmwareUpgrade(context.Background(), bmcAPI(endpoint, token), filePath)
}

func getFlashProgressEP(endpoint, token string) (*flashStatusResponse, error) {
	return getFlashStatus(context.Background(), endpoint, token)
}

func cancelFirmwareUploadEP(endpoint, token, handle string) error {
	return cancelFirmwareUpload(context.Background(), bmcAPI(endpoint, token), handle)
}

func uploadFirmwareDataEP(endpoint, token, handle string, file *os.File, filePath string) error {
	return uploadFirmwareData(context.Background(), bmcAPI(endpoint, token), handle, file, filePath)
}

func fetchSDCardInfoEP(endpoint, token string) ([]sdcardInfo, error) {
	return fetchSDCardInfo(context.Background(), bmcAPI(endpoint, token))
}

func checkBMCReadyEP(endpoint, token string) bool {
	return checkBMCReady(context.Background(), bmcAPI(endpoint, token))
}
