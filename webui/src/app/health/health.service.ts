import { inject, Injectable, OnDestroy } from "@angular/core";
import { Apollo } from "apollo-angular";
import {
  BehaviorSubject,
  catchError,
  distinctUntilChanged,
  EMPTY,
  map,
  retry,
  Subscription,
  switchMap,
  tap,
} from "rxjs";
import { AuthService } from "../auth/auth.service";
import * as generated from "../graphql/generated";
import { filterComplete } from "../graphql/util/filter-complete";

export type HealthStatus =
  | generated.HealthStatus
  | "started"
  | "error"
  | "degraded";

const icons: Record<HealthStatus, string> = {
  error: "error",
  degraded: "warning",
  down: "warning",
  unknown: "pending",
  inactive: "circle",
  up: "check_circle",
  started: "play_circle",
};

type Check = generated.HealthCheck & {
  icon: string;
};

type Worker = generated.Worker & {
  icon: string;
};

type Result = {
  status: HealthStatus;
  checks: Check[];
  workers: Worker[];
  error: Error | null;
  icon: string;
};

const initialResult: Result = {
  status: "unknown",
  checks: [],
  icon: icons.unknown,
  workers: [],
  error: null,
};

const pollInterval = 10000;

@Injectable({
  providedIn: "root",
})
export class HealthService implements OnDestroy {
  private apollo = inject(Apollo);
  private auth = inject(AuthService);

  private resultSubject = new BehaviorSubject<Result>(initialResult);

  result$ = this.resultSubject.asObservable();

  result = initialResult;

  private subscription = new Subscription();

  constructor() {
    this.subscription.add(
      this.result$.subscribe((result) => {
        this.result = result;
      }),
    );
    this.subscription.add(
      this.auth.state$
        .pipe(
          map((s) => !s.enabled || s.authenticated || s.allowAnonymousRead),
          distinctUntilChanged(),
          switchMap((canRead) => {
            if (!canRead) {
              this.resultSubject.next(initialResult);
              return EMPTY;
            }
            return this.apollo
              .watchQuery<
                generated.HealthCheckQuery,
                generated.HealthCheckQueryVariables
              >({
                query: generated.HealthCheckDocument,
                fetchPolicy: "no-cache",
                returnPartialData: false,
                pollInterval,
              })
              .valueChanges.pipe(
                filterComplete(),
                map(
                  (r): Result => ({
                    status:
                      r.data.health.status === "down"
                        ? "degraded"
                        : r.data.health.status,
                    checks: r.data.health.checks.map((c) => ({
                      ...c,
                      icon: icons[c.status],
                    })),
                    workers: r.data.workers.listAll.workers.map((w) => ({
                      ...w,
                      icon: icons[w.started ? "started" : "inactive"],
                    })),
                    icon: icons[r.data.health.status],
                    error: null,
                  }),
                ),
                tap({
                  error: (error: Error) => {
                    this.resultSubject.next({
                      status: "error",
                      checks: [],
                      workers: [],
                      error,
                      icon: icons.error,
                    });
                  },
                }),
                retry({ delay: pollInterval }),
                catchError(() => EMPTY),
              );
          }),
        )
        .subscribe((result) => this.resultSubject.next(result)),
    );
  }

  ngOnDestroy(): void {
    this.subscription.unsubscribe();
  }
}
