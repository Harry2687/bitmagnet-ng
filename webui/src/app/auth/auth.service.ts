import { inject, Injectable } from "@angular/core";
import {
  BehaviorSubject,
  catchError,
  forkJoin,
  map,
  Observable,
  of,
  switchMap,
  tap,
} from "rxjs";
import { Apollo } from "apollo-angular";
import * as generated from "../graphql/generated";

export const authTokenStorageKey = "bitmagnet.auth.token";

export type AuthState = {
  loaded: boolean;
  enabled: boolean;
  allowAnonymousRead: boolean;
  hasUsers: boolean;
  proxyEnabled: boolean;
  authenticated: boolean;
  authMethod: string;
  role: string;
  username: string;
  user?: generated.AuthUserFieldsFragment;
};

const defaultState: AuthState = {
  loaded: false,
  enabled: false,
  allowAnonymousRead: false,
  hasUsers: false,
  proxyEnabled: false,
  authenticated: false,
  authMethod: "disabled",
  role: "admin",
  username: "",
};

const failedRefreshState: AuthState = {
  loaded: true,
  enabled: true,
  allowAnonymousRead: false,
  hasUsers: true,
  proxyEnabled: false,
  authenticated: false,
  authMethod: "none",
  role: "",
  username: "",
};

@Injectable({
  providedIn: "root",
})
export class AuthService {
  private apollo = inject(Apollo);

  private stateSubject = new BehaviorSubject<AuthState>(defaultState);
  state$ = this.stateSubject.asObservable();

  private loadedOnce = false;

  get state(): AuthState {
    return this.stateSubject.getValue();
  }

  get enabled(): boolean {
    return this.state.enabled;
  }

  get authenticated(): boolean {
    return this.state.authenticated;
  }

  get isAdmin(): boolean {
    const s = this.state;
    if (!s.enabled) {
      return true;
    }
    return s.authenticated && s.role === "admin";
  }

  get isProxyAuth(): boolean {
    return this.state.authMethod === "proxy";
  }

  get displayName(): string {
    return this.state.username || this.state.user?.username || "";
  }

  get canRead(): boolean {
    const s = this.state;
    if (!s.enabled) {
      return true;
    }
    return s.authenticated || s.allowAnonymousRead;
  }

  get requiresLogin(): boolean {
    const s = this.state;
    if (!s.enabled) {
      return false;
    }
    return s.loaded && !this.canRead;
  }

  getToken(): string | null {
    if (typeof localStorage === "undefined") {
      return null;
    }
    return localStorage.getItem(authTokenStorageKey);
  }

  private setToken(token: string | null): void {
    if (typeof localStorage === "undefined") {
      return;
    }
    if (token) {
      localStorage.setItem(authTokenStorageKey, token);
    } else {
      localStorage.removeItem(authTokenStorageKey);
    }
  }

  load(): void {
    if (this.loadedOnce) {
      return;
    }
    this.loadedOnce = true;
    this.refresh().subscribe();
  }

  refresh(): Observable<AuthState> {
    return forkJoin({
      status: this.apollo.query<generated.AuthStatusQuery>({
        query: generated.AuthStatusDocument,
        fetchPolicy: "network-only",
      }),
      me: this.apollo.query<generated.AuthMeQuery>({
        query: generated.AuthMeDocument,
        fetchPolicy: "network-only",
      }),
    }).pipe(
      map(({ status, me }) => {
        const st = status.data!.auth.status;
        const m = me.data!.auth.me;
        return {
          loaded: true,
          enabled: st.enabled,
          allowAnonymousRead: st.allowAnonymousRead,
          hasUsers: st.hasUsers,
          proxyEnabled: st.proxyEnabled,
          authenticated: m.authenticated,
          authMethod: m.authMethod,
          role: m.role,
          username: m.username,
          user: m.user ?? undefined,
        } satisfies AuthState;
      }),
      tap((next) => {
        if (next.enabled && !next.authenticated && this.getToken()) {
          this.setToken(null);
        }
        this.stateSubject.next(next);
      }),
      catchError(() => {
        const fallback: AuthState = {
          ...failedRefreshState,
        };
        this.stateSubject.next(fallback);
        return of(fallback);
      }),
    );
  }

  login(username: string, password: string): Observable<AuthState> {
    return this.apollo
      .mutate<
        generated.AuthLoginMutation,
        generated.AuthLoginMutationVariables
      >({
        mutation: generated.AuthLoginDocument,
        variables: { username, password },
        fetchPolicy: "no-cache",
      })
      .pipe(
        tap((r) => {
          const res = r.data?.auth.login;
          if (res?.token) {
            this.setToken(res.token);
          }
        }),
        switchMap(() => this.refresh()),
      );
  }

  setupInitialAdmin(username: string, password: string): Observable<AuthState> {
    return this.apollo
      .mutate<
        generated.AuthSetupInitialAdminMutation,
        generated.AuthSetupInitialAdminMutationVariables
      >({
        mutation: generated.AuthSetupInitialAdminDocument,
        variables: { username, password },
        fetchPolicy: "no-cache",
      })
      .pipe(
        tap((r) => {
          const res = r.data?.auth.setupInitialAdmin;
          if (res?.token) {
            this.setToken(res.token);
          }
        }),
        switchMap(() => this.refresh()),
      );
  }

  logout(): Observable<AuthState> {
    this.setToken(null);
    void this.apollo.client?.clearStore?.().catch(() => undefined);
    return this.refresh();
  }
}
