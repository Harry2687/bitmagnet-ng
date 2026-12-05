import { ComponentFixture, TestBed, waitForAsync } from "@angular/core/testing";
import { By } from "@angular/platform-browser";
import { TranslocoService } from "@jsverse/transloco";
import { Apollo } from "apollo-angular";
import { of } from "rxjs";
import { appConfig } from "../app.config";
import { AuthService } from "./auth.service";
import { LoginComponent } from "./login.component";

const mockApollo = (hasUsers: boolean) => ({
  query: jasmine.createSpy("query").and.callFake((opts: { query: unknown }) => {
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
              hasUsers,
            },
          },
        },
      });
    }
    return of({
      data: {
        auth: {
          me: {
            authenticated: false,
            authMethod: "anonymous",
            role: "anonymous",
            user: null,
          },
        },
      },
    });
  }),
  mutate: jasmine.createSpy("mutate"),
});

describe("LoginComponent", () => {
  let component: LoginComponent;
  let fixture: ComponentFixture<LoginComponent>;

  beforeEach(waitForAsync(async () => {
    await TestBed.configureTestingModule({
      providers: [
        ...appConfig.providers,
        { provide: Apollo, useValue: mockApollo(true) },
      ],
    }).compileComponents();
  }));

  beforeEach(async () => {
    TestBed.inject(TranslocoService).setTranslation({}, "en");
    fixture = TestBed.createComponent(LoginComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  });

  it("submits login credentials through AuthService", () => {
    const auth = fixture.debugElement.injector.get(AuthService);
    const loginSpy = spyOn(auth, "login").and.returnValue(of(auth.state));

    component.usernameControl.setValue("admin");
    component.passwordControl.setValue("password123");
    expect(component.canSubmit).toBeTrue();

    component.submit();
    expect(loginSpy).toHaveBeenCalledWith("admin", "password123");
  });

  it("handles native form submit event without page reload", () => {
    const auth = fixture.debugElement.injector.get(AuthService);
    const loginSpy = spyOn(auth, "login").and.returnValue(of(auth.state));

    component.usernameControl.setValue("admin");
    component.passwordControl.setValue("password123");
    fixture.detectChanges();

    const formDebugEl = fixture.debugElement.query(By.css("form"));
    expect(formDebugEl).not.toBeNull();
    const formEl = formDebugEl.nativeElement as HTMLFormElement;
    const event = new Event("submit", { cancelable: true });
    formEl.dispatchEvent(event);

    expect(event.defaultPrevented).toBeTrue();
    expect(loginSpy).toHaveBeenCalledWith("admin", "password123");
  });
});
