import type { ReactNode } from "react";
import { CircleAlert, RefreshCw } from "lucide-react";
import { cn } from "cn";

import { Button } from "@/components/ui/button";

interface ErrorStateProps {
  title?: string;
  description?: string;
  onRetry?: () => void;
  retrying?: boolean;
  /** `page` fills the viewport for guards; `inline` fits inside a table cell. */
  variant?: "page" | "inline";
  children?: ReactNode;
  className?: string;
}

const ErrorState = ({
  title = "Something went wrong",
  description,
  onRetry,
  retrying = false,
  variant = "page",
  children,
  className,
}: ErrorStateProps) => {
  const retryButton = onRetry ? (
    <Button
      type="button"
      size={variant === "inline" ? "sm" : "default"}
      variant="outline"
      onClick={onRetry}
      disabled={retrying}
    >
      <RefreshCw className={cn("size-4", retrying && "animate-spin")} />
      {retrying ? "Retrying..." : "Retry"}
    </Button>
  ) : null;

  if (variant === "inline") {
    return (
      <div
        role="alert"
        className={cn(
          "flex flex-col items-center justify-center gap-2 py-2 text-center",
          className,
        )}
      >
        <p className="font-medium text-destructive">{title}</p>
        {description && (
          <p className="max-w-md text-sm text-muted-foreground">{description}</p>
        )}
        {retryButton}
        {children}
      </div>
    );
  }

  return (
    <div
      role="alert"
      className={cn(
        "flex min-h-svh flex-col items-center justify-center gap-3 p-6 text-center",
        className,
      )}
    >
      <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-destructive/15 text-destructive">
        <CircleAlert className="size-5" />
      </span>
      <div className="space-y-1">
        <p className="font-semibold">{title}</p>
        {description && (
          <p className="max-w-md text-sm text-muted-foreground">{description}</p>
        )}
      </div>
      {retryButton}
      {children}
    </div>
  );
};

export default ErrorState;
