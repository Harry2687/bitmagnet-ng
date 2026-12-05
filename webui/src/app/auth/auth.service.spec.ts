import { TestBed } from "@angular/core/testing";
import { of } from "rxjs";
import { Apollo } from "apollo-angular";
import { appConfig } from "../app.config";
import { AuthService, authTokenStorageKey } from "./auth.service";

describe("AuthService", () => {
  beforeEach(() => {
    localStorage.removeItem(authTokenStorageKey);
  });

  afterEach(() => {
    localStorage.removeItem(authTokenStorageKey);
  });

  it("treats disabled auth as full admin access", () => {
    TestBed.configureTestingModule(appConfig);
    const service = TestBed.inject(AuthService);

    expect(service.enabled).toBeFalse();
    expect(service.canRead).toBeTrue();
    expect(service.isAdmin).toBeTrue();
    expect(service.requiresLogin).toBeFalse();
  });

  it("tracks read_only, anonymous read, and admin states on refresh", () => {
    const querySpy = jasmine
      .createSpy("query")
      .and.callFake((opts: { query: unknown }) => {
        const docName =
          (opts.query as { definitions?: Array<{ name?: { value?: string } }> })
            ?.definitions?.[0]?.name?.value ?? "";
        if (docName === "AuthStatus") {
          return of({
            data: {
              auth: {
                status: {
                  enabled: true,
                  allowAnonymousRead: false,
                  hasUsers: true,
                  proxyEnabled: false,
                },
              },
            },
          });
        }
        return of({
          data: {
            auth: {
              me: {
                authenticated: true,
                authMethod: "jwt",
                role: "read_only",
                username: "reader",
                user: {
                  id: "u1",
                  username: "reader",
                  role: "read_only",
                  enabled: true,
                  createdAt: "2026-12-05T00:00:00Z",
                  updatedAt: "2026-12-05T00:00:00Z",
                },
              },
            },
          },
        });
      });

    TestBed.configureTestingModule({
      providers: [
        ...appConfig.providers,
        {
          provide: Apollo,
          useValue: { query: querySpy, mutate: jasmine.createSpy("mutate") },
        },
      ],
    });

    const service = TestBed.inject(AuthService);
    service.refresh().subscribe();

    expect(service.enabled).toBeTrue();
    expect(service.authenticated).toBeTrue();
    expect(service.canRead).toBeTrue();
    expect(service.isAdmin).toBeFalse();
    expect(service.requiresLogin).toBeFalse();
    expect(service.isProxyAuth).toBeFalse();
    expect(service.displayName).toEqual("reader");
    expect(service.state.user?.username).toEqual("reader");
  });

  it("supports synthetic proxy-authenticated admin sessions", () => {
    const querySpy = jasmine
      .createSpy("query")
      .and.callFake((opts: { query: unknown }) => {
        const docName =
          (opts.query as { definitions?: Array<{ name?: { value?: string } }> })
            ?.definitions?.[0]?.name?.value ?? "";
        if (docName === "AuthStatus") {
          return of({
            data: {
              auth: {
                status: {
                  enabled: true,
                  allowAnonymousRead: false,
                  hasUsers: false,
                  proxyEnabled: true,
                },
              },
            },
          });
        }
        return of({
          data: {
            auth: {
              me: {
                authenticated: true,
                authMethod: "proxy",
                role: "admin",
                username: "alice",
                user: null,
              },
            },
          },
        });
      });

    TestBed.configureTestingModule({
      providers: [
        ...appConfig.providers,
        {
          provide: Apollo,
          useValue: { query: querySpy, mutate: jasmine.createSpy("mutate") },
        },
      ],
    });

    const service = TestBed.inject(AuthService);
    service.refresh().subscribe();

    expect(service.enabled).toBeTrue();
    expect(service.state.proxyEnabled).toBeTrue();
    expect(service.authenticated).toBeTrue();
    expect(service.isProxyAuth).toBeTrue();
    expect(service.isAdmin).toBeTrue();
    expect(service.displayName).toEqual("alice");
    expect(service.state.user).toBeUndefined();
  });
});
