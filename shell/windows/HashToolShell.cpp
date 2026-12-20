#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#define _WIN32_WINNT 0x0A00

#include <windows.h>
#include <shlobj.h>
#include <shobjidl.h>
#include <shlguid.h>
#include <shellapi.h>
#include <knownfolders.h>

#include <cstring>
#include <cwchar>
#include <new>
#include <string>
#include <vector>

namespace {

const GUID kClsidHashToolShell = {
    0x8ada5648, 0xd862, 0x4f4a, {0x9e, 0x76, 0xf7, 0xc2, 0x6a, 0x35, 0x11, 0xa7}};

HINSTANCE g_instance = nullptr;
LONG g_dllRefs = 0;

std::wstring JoinPath(const std::wstring& directory, const std::wstring& child) {
    std::wstring result = directory;
    if (!result.empty() && result.back() != L'\\' && result.back() != L'/') {
        result.push_back(L'\\');
    }
    result += child;
    return result;
}

bool EnsureDirectory(const std::wstring& directory) {
    const DWORD attributes = GetFileAttributesW(directory.c_str());
    if (attributes != INVALID_FILE_ATTRIBUTES &&
        (attributes & FILE_ATTRIBUTE_DIRECTORY) != 0) {
        return true;
    }
    if (CreateDirectoryW(directory.c_str(), nullptr) != FALSE) {
        return true;
    }
    return GetLastError() == ERROR_ALREADY_EXISTS;
}

HRESULT WriteUtf8PathList(const std::vector<std::wstring>& paths, std::wstring* listPath) {
    PWSTR localAppData = nullptr;
    HRESULT hr = SHGetKnownFolderPath(FOLDERID_LocalAppData, KF_FLAG_CREATE, nullptr, &localAppData);
    if (FAILED(hr) || localAppData == nullptr) {
        return FAILED(hr) ? hr : E_FAIL;
    }

    const std::wstring root = JoinPath(localAppData, L"HashTool");
    CoTaskMemFree(localAppData);
    const std::wstring pending = JoinPath(root, L"pending");
    if (!EnsureDirectory(root) || !EnsureDirectory(pending)) {
        return HRESULT_FROM_WIN32(GetLastError());
    }

    std::string payload;
    for (const std::wstring& path : paths) {
        const int needed = WideCharToMultiByte(
            CP_UTF8, 0, path.c_str(), -1, nullptr, 0, nullptr, nullptr);
        if (needed <= 0) {
            return HRESULT_FROM_WIN32(GetLastError());
        }
        std::string utf8(static_cast<size_t>(needed), '\0');
        if (WideCharToMultiByte(
                CP_UTF8, 0, path.c_str(), -1, &utf8[0], needed, nullptr, nullptr) <= 0) {
            return HRESULT_FROM_WIN32(GetLastError());
        }
        utf8.resize(static_cast<size_t>(needed - 1));
        payload += utf8;
        payload.push_back('\0');
    }
    if (payload.empty()) {
        return E_INVALIDARG;
    }
    if (payload.size() > MAXDWORD) {
        return HRESULT_FROM_WIN32(ERROR_FILE_TOO_LARGE);
    }

    GUID guid{};
    hr = CoCreateGuid(&guid);
    if (FAILED(hr)) {
        return hr;
    }
    wchar_t guidText[64] = {};
    if (StringFromGUID2(guid, guidText, static_cast<int>(_countof(guidText))) == 0) {
        return E_FAIL;
    }

    const std::wstring file = JoinPath(pending, std::wstring(guidText) + L".paths");
    HANDLE handle = CreateFileW(
        file.c_str(), GENERIC_WRITE, 0, nullptr, CREATE_NEW,
        FILE_ATTRIBUTE_TEMPORARY, nullptr);
    if (handle == INVALID_HANDLE_VALUE) {
        return HRESULT_FROM_WIN32(GetLastError());
    }

    DWORD written = 0;
    const BOOL ok = WriteFile(
        handle, payload.data(), static_cast<DWORD>(payload.size()), &written, nullptr);
    const DWORD writeError = ok ? ERROR_SUCCESS : GetLastError();
    CloseHandle(handle);
    if (!ok || static_cast<size_t>(written) != payload.size()) {
        DeleteFileW(file.c_str());
        return HRESULT_FROM_WIN32(writeError != ERROR_SUCCESS ? writeError : ERROR_WRITE_FAULT);
    }

    *listPath = file;
    return S_OK;
}

bool TryShellExecute(const std::wstring& executable, const std::wstring& parameters) {
    SHELLEXECUTEINFOW info{};
    info.cbSize = sizeof(info);
    info.fMask = SEE_MASK_FLAG_NO_UI | SEE_MASK_NOASYNC;
    info.lpVerb = L"open";
    info.lpFile = executable.c_str();
    info.lpParameters = parameters.c_str();
    info.nShow = SW_SHOWNORMAL;
    return ShellExecuteExW(&info) != FALSE;
}

HRESULT LaunchGui(const std::wstring& listPath) {
    const std::wstring parameters =
        L"--paths-file \"" + listPath + L"\" --autostart";

    // The AppExecutionAlias declared by the MSIX package is the normal path.
    if (TryShellExecute(L"hashtool-gui.exe", parameters)) {
        return S_OK;
    }

    // Also support an unpackaged development layout with both binaries beside
    // the DLL. This is a fallback, not a second installation mode.
    wchar_t modulePath[MAX_PATH] = {};
    const DWORD length = GetModuleFileNameW(
        g_instance, modulePath, static_cast<DWORD>(_countof(modulePath)));
    if (length > 0 && length < _countof(modulePath)) {
        std::wstring executable(modulePath, length);
        const size_t slash = executable.find_last_of(L"\\/");
        if (slash != std::wstring::npos) {
            executable.resize(slash + 1);
            executable += L"hashtool-gui.exe";
            if (TryShellExecute(executable, parameters)) {
                return S_OK;
            }
        }
    }

    return HRESULT_FROM_WIN32(GetLastError());
}

HRESULT LaunchHashTool(const std::vector<std::wstring>& paths) {
    std::wstring listPath;
    HRESULT hr = WriteUtf8PathList(paths, &listPath);
    if (FAILED(hr)) {
        MessageBoxW(
            nullptr,
            L"HashTool could not create a temporary selection list.",
            L"HashTool",
            MB_OK | MB_ICONERROR);
        return hr;
    }

    hr = LaunchGui(listPath);
    if (FAILED(hr)) {
        DeleteFileW(listPath.c_str());
        MessageBoxW(
            nullptr,
            L"HashTool could not be started. Reinstall the MSIX package and try again.",
            L"HashTool",
            MB_OK | MB_ICONERROR);
        return hr;
    }
    return S_OK;
}

HRESULT CopyAnsi(char* destination, UINT capacity, const char* source) {
    if (destination == nullptr || capacity == 0) {
        return E_INVALIDARG;
    }
    const size_t length = std::strlen(source);
    if (length + 1 > capacity) {
        return E_FAIL;
    }
    std::memcpy(destination, source, length + 1);
    return S_OK;
}

HRESULT CopyWide(char* destination, UINT capacity, const wchar_t* source) {
    if (destination == nullptr || capacity == 0) {
        return E_INVALIDARG;
    }
    wchar_t* wide = reinterpret_cast<wchar_t*>(destination);
    const size_t length = std::wcslen(source);
    if (length + 1 > capacity) {
        return E_FAIL;
    }
    std::memcpy(wide, source, (length + 1) * sizeof(wchar_t));
    return S_OK;
}

class HashToolContextMenu final : public IShellExtInit, public IContextMenu {
public:
    HashToolContextMenu() {
        InterlockedIncrement(&g_dllRefs);
    }

    ~HashToolContextMenu() {
        InterlockedDecrement(&g_dllRefs);
    }

    STDMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (ppv == nullptr) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown)) {
            *ppv = static_cast<IUnknown*>(static_cast<IShellExtInit*>(this));
        } else if (IsEqualIID(riid, IID_IShellExtInit)) {
            *ppv = static_cast<IShellExtInit*>(this);
        } else if (IsEqualIID(riid, IID_IContextMenu)) {
            *ppv = static_cast<IContextMenu*>(this);
        } else {
            return E_NOINTERFACE;
        }
        AddRef();
        return S_OK;
    }

    STDMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(InterlockedIncrement(&refCount_));
    }

    STDMETHODIMP_(ULONG) Release() override {
        const LONG count = InterlockedDecrement(&refCount_);
        if (count == 0) {
            delete this;
        }
        return static_cast<ULONG>(count);
    }

    STDMETHODIMP Initialize(
        PCIDLIST_ABSOLUTE,
        IDataObject* dataObject,
        HKEY) override {
        paths_.clear();
        if (dataObject == nullptr) {
            return E_INVALIDARG;
        }

        IShellItemArray* items = nullptr;
        HRESULT hr = SHCreateShellItemArrayFromDataObject(
            dataObject, IID_IShellItemArray, reinterpret_cast<void**>(&items));
        if (FAILED(hr) || items == nullptr) {
            return FAILED(hr) ? hr : E_FAIL;
        }

        DWORD count = 0;
        hr = items->GetCount(&count);
        if (SUCCEEDED(hr)) {
            for (DWORD i = 0; i < count; ++i) {
                IShellItem* item = nullptr;
                if (FAILED(items->GetItemAt(i, &item)) || item == nullptr) {
                    continue;
                }
                PWSTR path = nullptr;
                if (SUCCEEDED(item->GetDisplayName(SIGDN_FILESYSPATH, &path)) &&
                    path != nullptr) {
                    paths_.emplace_back(path);
                    CoTaskMemFree(path);
                }
                item->Release();
            }
        }
        items->Release();
        return paths_.empty() ? E_FAIL : S_OK;
    }

    STDMETHODIMP QueryContextMenu(
        HMENU menu,
        UINT indexMenu,
        UINT idCmdFirst,
        UINT idCmdLast,
        UINT flags) override {
        if ((flags & CMF_DEFAULTONLY) != 0 || paths_.empty()) {
            return MAKE_HRESULT(SEVERITY_SUCCESS, 0, 0);
        }
        if (idCmdFirst > idCmdLast) {
            return E_FAIL;
        }

        HMENU submenu = CreatePopupMenu();
        if (submenu == nullptr) {
            return E_OUTOFMEMORY;
        }
        if (AppendMenuW(submenu, MF_STRING | MF_ENABLED, idCmdFirst, L"Hash with HashTool...") == FALSE) {
            DestroyMenu(submenu);
            return E_FAIL;
        }
        if (InsertMenuW(
                menu,
                indexMenu,
                MF_POPUP | MF_BYPOSITION | MF_STRING | MF_ENABLED,
                reinterpret_cast<UINT_PTR>(submenu),
                L"HashTool") == FALSE) {
            DestroyMenu(submenu);
            return E_FAIL;
        }
        return MAKE_HRESULT(SEVERITY_SUCCESS, 0, 1);
    }

    STDMETHODIMP InvokeCommand(LPCMINVOKECOMMANDINFO info) override {
        if (info == nullptr) {
            return E_INVALIDARG;
        }
        if (HIWORD(reinterpret_cast<DWORD_PTR>(info->lpVerb)) != 0) {
            return E_INVALIDARG;
        }
        if (LOWORD(reinterpret_cast<DWORD_PTR>(info->lpVerb)) != 0) {
            return E_INVALIDARG;
        }
        if (paths_.empty()) {
            return E_FAIL;
        }
        return LaunchHashTool(paths_);
    }

    STDMETHODIMP GetCommandString(
        UINT_PTR idCmd,
        UINT type,
        UINT*,
        CHAR* name,
        UINT capacity) override {
        if (idCmd != 0) {
            return E_INVALIDARG;
        }
        switch (type) {
        case GCS_VERBA:
            return CopyAnsi(name, capacity, "hashwithhashtool");
        case GCS_HELPTEXTA:
            return CopyAnsi(name, capacity, "Hash with HashTool...");
        case GCS_VALIDATEA:
            return S_OK;
        case GCS_VERBW:
            return CopyWide(name, capacity, L"hashwithhashtool");
        case GCS_HELPTEXTW:
            return CopyWide(name, capacity, L"Hash with HashTool...");
        case GCS_VALIDATEW:
            return S_OK;
        default:
            return E_INVALIDARG;
        }
    }

private:
    LONG refCount_ = 1;
    std::vector<std::wstring> paths_;
};

class HashToolClassFactory final : public IClassFactory {
public:
    HashToolClassFactory() {
        InterlockedIncrement(&g_dllRefs);
    }

    ~HashToolClassFactory() {
        InterlockedDecrement(&g_dllRefs);
    }

    STDMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (ppv == nullptr) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IClassFactory)) {
            *ppv = static_cast<IClassFactory*>(this);
            AddRef();
            return S_OK;
        }
        return E_NOINTERFACE;
    }

    STDMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(InterlockedIncrement(&refCount_));
    }

    STDMETHODIMP_(ULONG) Release() override {
        const LONG count = InterlockedDecrement(&refCount_);
        if (count == 0) {
            delete this;
        }
        return static_cast<ULONG>(count);
    }

    STDMETHODIMP CreateInstance(
        IUnknown* outer,
        REFIID riid,
        void** ppv) override {
        if (ppv == nullptr) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (outer != nullptr) {
            return CLASS_E_NOAGGREGATION;
        }
        HashToolContextMenu* object = new (std::nothrow) HashToolContextMenu();
        if (object == nullptr) {
            return E_OUTOFMEMORY;
        }
        const HRESULT hr = object->QueryInterface(riid, ppv);
        object->Release();
        return hr;
    }

    STDMETHODIMP LockServer(BOOL lock) override {
        if (lock) {
            InterlockedIncrement(&g_dllRefs);
        } else {
            InterlockedDecrement(&g_dllRefs);
        }
        return S_OK;
    }

private:
    LONG refCount_ = 1;
};

}  // namespace

BOOL WINAPI DllMain(HINSTANCE instance, DWORD reason, LPVOID) {
    if (reason == DLL_PROCESS_ATTACH) {
        g_instance = instance;
        DisableThreadLibraryCalls(instance);
    }
    return TRUE;
}

STDAPI DllCanUnloadNow() {
    return g_dllRefs == 0 ? S_OK : S_FALSE;
}

STDAPI DllGetClassObject(REFCLSID clsid, REFIID riid, void** ppv) {
    if (ppv == nullptr) {
        return E_POINTER;
    }
    *ppv = nullptr;
    if (!IsEqualGUID(clsid, kClsidHashToolShell)) {
        return CLASS_E_CLASSNOTAVAILABLE;
    }
    HashToolClassFactory* factory = new (std::nothrow) HashToolClassFactory();
    if (factory == nullptr) {
        return E_OUTOFMEMORY;
    }
    const HRESULT hr = factory->QueryInterface(riid, ppv);
    factory->Release();
    return hr;
}
