//go:build windows

package app

import "golang.org/x/sys/windows/registry"

func tunRightsReady(string) bool  { return false }
func grantTunRights(string) error { return nil }

func defaultBrowserID() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\https\UserChoice`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("ProgId")
	return v
}
