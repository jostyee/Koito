import { getCfg, type User } from "api/api";
import { createContext, useContext, useEffect, useState } from "react";
import pkg from "../../package.json";
import semver from "semver";
import { setForcedTimezone } from "~/tz";

function isNewerVersion(current: string, latest: string): boolean {
  return semver.gt(latest, current);
}

interface AppContextType {
  user: User | null | undefined;
  configurableHomeActivity: boolean;
  homeItems: number;
  defaultTheme: string;
  forceTz: string | undefined;
  oidcEnabled: boolean;
  oidcProviderName: string;
  oidcDisablePasswordLogin: boolean;
  oidcError: string;
  clearOidcError: () => void;
  currentVersion: string;
  updateAvailable: boolean;
  firstActivity: Date | undefined;
  setConfigurableHomeActivity: (value: boolean) => void;
  setHomeItems: (value: number) => void;
  setUsername: (value: string) => void;
}

const AppContext = createContext<AppContextType | undefined>(undefined);

export const useAppContext = () => {
  const context = useContext(AppContext);
  if (context === undefined) {
    throw new Error("useAppContext must be used within an AppProvider");
  }
  return context;
};

export const AppProvider = ({ children }: { children: React.ReactNode }) => {
  const [user, setUser] = useState<User | null | undefined>(undefined);
  const [defaultTheme, setDefaultTheme] = useState<string | undefined>(
    undefined,
  );
  const [forceTz, setForceTz] = useState<string | undefined>(undefined);
  const [oidcEnabled, setOidcEnabled] = useState<boolean>(false);
  const [oidcProviderName, setOidcProviderName] = useState<string>("SSO");
  const [oidcDisablePasswordLogin, setOidcDisablePasswordLogin] =
    useState<boolean>(false);
  const [oidcError, setOidcError] = useState<string>("");
  const clearOidcError = () => setOidcError("");
  const [configurableHomeActivity, setConfigurableHomeActivity] =
    useState<boolean>(false);
  const [homeItems, setHomeItems] = useState<number>(0);

  const setUsername = (value: string) => {
    if (!user) {
      return;
    }
    setUser({ ...user, username: value });
  };

  const currentVersion = import.meta.env.VITE_KOITO_VERSION || pkg.version;

  const [updateAvailable, setUpdateAvailable] = useState<boolean>(false);
  const [firstActivity, setFirstActivity] = useState<Date | undefined>();

  useEffect(() => {
    fetch("/apis/web/v1/user")
      .then((res) => res.json())
      .then((data) => {
        data.error ? setUser(null) : setUser(data);
      })
      .catch(() => setUser(null));

    setConfigurableHomeActivity(true);
    setHomeItems(12);

    const params = new URLSearchParams(window.location.search);
    const errParam = params.get("oidc_error");
    if (errParam) {
      setOidcError(errParam);
      params.delete("oidc_error");
      const nextSearch = params.toString();
      const nextUrl =
        window.location.pathname +
        (nextSearch ? `?${nextSearch}` : "") +
        window.location.hash;
      window.history.replaceState({}, "", nextUrl);
    }

    getCfg().then((cfg) => {
      console.log(cfg);
      if (cfg.default_theme !== "") {
        setDefaultTheme(cfg.default_theme);
      } else {
        setDefaultTheme("yuu");
      }
      if (cfg.force_tz) {
        setForcedTimezone(cfg.force_tz);
        setForceTz(cfg.force_tz);
      }
      setOidcEnabled(Boolean(cfg.oidc_enabled));
      if (cfg.oidc_provider_name) {
        setOidcProviderName(cfg.oidc_provider_name);
      }
      setOidcDisablePasswordLogin(Boolean(cfg.oidc_disable_password_login));
    });

    fetch("/apis/web/v1/first-activity")
      .then((r) => r.json())
      .then((data) => {
        if (!data.error) {
          setFirstActivity(new Date(data.time));
        }
      })
      .catch(() => {});
  }, []);

  // Block rendering the app until config is loaded
  if (user === undefined || defaultTheme === undefined) {
    return null;
  }

  const contextValue: AppContextType = {
    user,
    configurableHomeActivity,
    homeItems,
    defaultTheme,
    forceTz,
    oidcEnabled,
    oidcProviderName,
    oidcDisablePasswordLogin,
    oidcError,
    clearOidcError,
    currentVersion,
    updateAvailable,
    firstActivity,
    setConfigurableHomeActivity,
    setHomeItems,
    setUsername,
  };

  return (
    <AppContext.Provider value={contextValue}>{children}</AppContext.Provider>
  );
};
