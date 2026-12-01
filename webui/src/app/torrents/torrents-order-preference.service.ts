import { Injectable, inject } from "@angular/core";
import { BrowserStorageService } from "../browser-storage/browser-storage.service";
import {
  defaultOrderBy,
  defaultQueryOrderBy,
  orderByOptions,
  OrderBySelection,
} from "./torrents-search.controller";

export const ORDER_BY_STORAGE_KEY = "bitmagnet-torrents-order-by";

@Injectable({ providedIn: "root" })
export class TorrentsOrderPreferenceService {
  private browserStorage = inject(BrowserStorageService);

  getStoredOrderBy(): OrderBySelection | undefined {
    const raw = this.browserStorage.get(ORDER_BY_STORAGE_KEY);
    if (!raw) {
      return undefined;
    }
    try {
      const parsed: unknown = JSON.parse(raw);
      if (
        typeof parsed === "object" &&
        parsed !== null &&
        "field" in parsed &&
        "descending" in parsed &&
        typeof parsed.field === "string" &&
        typeof parsed.descending === "boolean"
      ) {
        const valid = orderByOptions.some((opt) => opt.field === parsed.field);
        if (valid) {
          return {
            field: parsed.field as OrderBySelection["field"],
            descending: parsed.descending,
          };
        }
      }
    } catch {
      return undefined;
    }
    return undefined;
  }

  setStoredOrderBy(orderBy: OrderBySelection): void {
    this.browserStorage.set(
      ORDER_BY_STORAGE_KEY,
      JSON.stringify({
        field: orderBy.field,
        descending: orderBy.descending,
      }),
    );
  }

  resolveOrderBy(
    hasQuery: boolean,
    explicitDesc?: boolean | null,
  ): OrderBySelection {
    const stored = this.getStoredOrderBy();
    if (stored) {
      if (!hasQuery && stored.field === "relevance") {
        return {
          field: defaultOrderBy.field,
          descending: explicitDesc ?? defaultOrderBy.descending,
        };
      }
      return {
        field: stored.field,
        descending: explicitDesc ?? stored.descending,
      };
    }
    return {
      field: hasQuery ? defaultQueryOrderBy.field : defaultOrderBy.field,
      descending: explicitDesc ?? true,
    };
  }
}
