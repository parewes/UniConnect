package app

import (
	"fmt"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	. "github.com/parewes/UniConnect/desktop/logic"
)

var (
	crypt32         = windows.NewLazySystemDLL("crypt32.dll")
	procMsgGetParam = crypt32.NewProc("CryptMsgGetParam")
	procMsgClose    = crypt32.NewProc("CryptMsgClose")
	signers         sync.Map // путь, размер и время файла → чья подпись
)

// fileSigner — кто подписал файл; «» — подписи нет или она неверна. Свойства файла («издатель») может написать кто угодно, а подпись
// проверяет Windows. Сеть для этого не нужна: отозванные сертификаты здесь не ищутся.
func fileSigner(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	key := fmt.Sprint(path, "|", st.Size(), "|", st.ModTime().UnixNano())
	if v, ok := signers.Load(key); ok {
		return v.(string)
	}
	name := ""
	if signatureValid(path) {
		name = signerName(path)
	}
	signers.Store(key, name)
	return name
}

func rememberSigner(key, name string) { signers.LoadOrStore(key, name) }

// knownSigners — проверенные подписи: большие файлы не перечитываются при каждом запуске.
func knownSigners() M {
	out := M{}
	signers.Range(func(k, v any) bool {
		if len(out) < 500 {
			out[k.(string)] = v
		}
		return true
	})
	return out
}

func signatureValid(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	file := &windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: p}
	data := &windows.WinTrustData{
		Size: uint32(unsafe.Sizeof(windows.WinTrustData{})), UIChoice: windows.WTD_UI_NONE, RevocationChecks: windows.WTD_REVOKE_NONE, UnionChoice: windows.WTD_CHOICE_FILE,
		StateAction: windows.WTD_STATEACTION_VERIFY, FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(file), ProvFlags: windows.WTD_CACHE_ONLY_URL_RETRIEVAL,
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	data.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	return err == nil
}

func signerName(path string) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	var store, msg windows.Handle
	if windows.CryptQueryObject(windows.CERT_QUERY_OBJECT_FILE, unsafe.Pointer(p), windows.CERT_QUERY_CONTENT_FLAG_PKCS7_SIGNED_EMBED, windows.CERT_QUERY_FORMAT_FLAG_BINARY,
		0, nil, nil, nil, &store, &msg, nil) != nil {
		return ""
	}
	defer windows.CertCloseStore(store, 0)
	defer procMsgClose.Call(uintptr(msg))
	const signerCertInfo = 7 // CMSG_SIGNER_CERT_INFO_PARAM
	var n uint32
	if ok, _, _ := procMsgGetParam.Call(uintptr(msg), signerCertInfo, 0, 0, uintptr(unsafe.Pointer(&n))); ok == 0 || n == 0 {
		return ""
	}
	buf := make([]uint64, n/8+1) // выравнивание, как у структуры
	if ok, _, _ := procMsgGetParam.Call(uintptr(msg), signerCertInfo, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); ok == 0 {
		return ""
	}
	const encoding = windows.X509_ASN_ENCODING | windows.PKCS_7_ASN_ENCODING
	cert, err := windows.CertFindCertificateInStore(store, encoding, 0, windows.CERT_FIND_SUBJECT_CERT, unsafe.Pointer(&buf[0]), nil)
	if err != nil {
		return ""
	}
	defer windows.CertFreeCertificateContext(cert)
	name := make([]uint16, 256)
	k := windows.CertGetNameString(cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, 0, nil, &name[0], uint32(len(name)))
	if k <= 1 {
		return ""
	}
	return windows.UTF16ToString(name[:k])
}
