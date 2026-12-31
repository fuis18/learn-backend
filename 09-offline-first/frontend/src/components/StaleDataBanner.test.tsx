import { act, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { API_RESPONSE_EVENT, type ApiResponseDetail } from "@/lib/api";
import { renderWithProviders } from "@/test/utils";
import StaleDataBanner from "./StaleDataBanner";

const emitResponse = (source: "network" | "cache") => {
  act(() => {
    window.dispatchEvent(
      new CustomEvent<ApiResponseDetail>(API_RESPONSE_EVENT, {
        detail: { path: "/products", method: "GET", status: 200, source },
      }),
    );
  });
};

describe("StaleDataBanner", () => {
  it("stays hidden while every answer comes from the network", () => {
    renderWithProviders(<StaleDataBanner />);

    emitResponse("network");

    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });

  it("appears when an answer is served from the cache", () => {
    renderWithProviders(<StaleDataBanner />);

    emitResponse("cache");

    expect(
      screen.getByText("Showing saved data. Some information may be out of date."),
    ).toBeInTheDocument();
  });

  // The recovery flow of ConnectionBanner invalidates every query, the
  // refetch reaches the network again and this banner must step aside.
  it("disappears on the first fresh network answer", () => {
    renderWithProviders(<StaleDataBanner />);

    emitResponse("cache");
    emitResponse("network");

    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });

  it("stays up while consecutive answers keep coming from the cache", () => {
    renderWithProviders(<StaleDataBanner />);

    emitResponse("cache");
    emitResponse("cache");

    expect(screen.getByRole("status")).toBeInTheDocument();
  });
});
