import { act, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import ConnectionBanner from "./ConnectionBanner";
import { renderWithProviders } from "@/test/utils";
import { useConnectivityStore } from "@/store/connectivityStore";

vi.mock("@/lib/health", () => ({
  checkServerHealth: vi.fn(),
}));

const { checkServerHealth } = await import("@/lib/health");
const mockedHealth = vi.mocked(checkServerHealth);

describe("ConnectionBanner", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useConnectivityStore.setState({
      browserOnline: true,
      serverStatus: "unknown",
      checking: false,
    });
  });

  it("stays hidden while the server is healthy", async () => {
    mockedHealth.mockResolvedValue(true);
    renderWithProviders(<ConnectionBanner />);

    await waitFor(() =>
      expect(useConnectivityStore.getState().serverStatus).toBe("up"),
    );
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });

  it("shows the offline message when the browser loses connection", async () => {
    mockedHealth.mockResolvedValue(true);
    renderWithProviders(<ConnectionBanner />);

    act(() => {
      window.dispatchEvent(new Event("offline"));
    });

    expect(
      await screen.findByText(
        "You're offline. Check your internet connection.",
      ),
    ).toBeInTheDocument();

    act(() => {
      window.dispatchEvent(new Event("online"));
    });

    await waitFor(() =>
      expect(screen.queryByRole("status")).not.toBeInTheDocument(),
    );
  });

  it("shows the server banner when health fails and hides it on retry", async () => {
    mockedHealth.mockResolvedValueOnce(false).mockResolvedValue(true);
    renderWithProviders(<ConnectionBanner />);

    expect(
      await screen.findByText(
        "The server is unavailable. Trying to reconnect...",
      ),
    ).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: /Retry/ }));

    await waitFor(() =>
      expect(screen.queryByRole("status")).not.toBeInTheDocument(),
    );
  });
});
