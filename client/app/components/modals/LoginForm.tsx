import { login } from "api/api";
import { useEffect, useState } from "react";
import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";
import { useAppContext } from "~/providers/AppProvider";

export default function LoginForm() {
  const {
    oidcEnabled,
    oidcProviderName,
    oidcDisablePasswordLogin,
    oidcError,
    clearOidcError,
  } = useAppContext();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(oidcError);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [remember, setRemember] = useState(false);

  useEffect(() => {
    if (oidcError) {
      setError(oidcError);
    }
  }, [oidcError]);

  const loginHandler = () => {
    clearOidcError();
    if (username && password) {
      setLoading(true);
      login(username, password, remember)
        .then((r) => {
          if (r.status >= 200 && r.status < 300) {
            window.location.reload();
          } else {
            r.json().then((r) => setError(r.error));
          }
        })
        .catch((err) => setError(err));
      setLoading(false);
    } else if (username || password) {
      setError("username and password are required");
    }
  };

  const oidcLoginHandler = () => {
    clearOidcError();
    const returnTo = window.location.pathname + window.location.search;
    window.location.href = `/apis/web/v1/auth/oidc/login?return_to=${encodeURIComponent(returnTo)}`;
  };

  const showPasswordLogin = !oidcEnabled || !oidcDisablePasswordLogin;

  return (
    <>
      <SubHeader>Log In</SubHeader>
      <div className="flex flex-col items-center gap-4 w-full">
        <p>
          Logging in gives you access to <strong>admin tools</strong>, such as
          updating images, merging items, deleting items, and more.
        </p>
        {showPasswordLogin && (
          <form
            action="#"
            className="flex flex-col items-center gap-4 w-3/4"
            onSubmit={(e) => e.preventDefault()}
          >
            <input
              name="koito-username"
              type="text"
              placeholder="Username"
              className="w-full mx-auto fg bg rounded p-2"
              onChange={(e) => setUsername(e.target.value)}
            />
            <input
              name="koito-password"
              type="password"
              placeholder="Password"
              className="w-full mx-auto fg bg rounded p-2"
              onChange={(e) => setPassword(e.target.value)}
            />
            <div className="flex gap-2 items-center">
              <input
                type="checkbox"
                name="koito-remember"
                id="koito-remember"
                onChange={() => setRemember(!remember)}
              />
              <label htmlFor="koito-remember">Remember me</label>
            </div>
            <AsyncButton loading={loading} onClick={loginHandler}>
              Login
            </AsyncButton>
          </form>
        )}
        {oidcEnabled && showPasswordLogin && (
          <div className="flex items-center gap-3 w-3/4 my-1">
            <div className="flex-1 h-px bg-(--color-border)" />
            <span className="text-sm opacity-70">or</span>
            <div className="flex-1 h-px bg-(--color-border)" />
          </div>
        )}
        {oidcEnabled && (
          <div className="flex flex-col items-center w-3/4">
            <AsyncButton loading={false} onClick={oidcLoginHandler}>
              Login with {oidcProviderName || "SSO"}
            </AsyncButton>
          </div>
        )}
        <p className="error">{error}</p>
      </div>
    </>
  );
}
