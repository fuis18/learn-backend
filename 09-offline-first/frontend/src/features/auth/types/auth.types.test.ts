import { describe, expect, it } from "vitest";

import { loginSchema, registerSchema } from "./auth.types";

describe("loginSchema", () => {
  it("accepts a valid email and password", () => {
    const parsed = loginSchema.safeParse({
      email: "ada@example.com",
      password: "password123",
    });
    expect(parsed.success).toBe(true);
  });

  it("rejects an invalid email", () => {
    const parsed = loginSchema.safeParse({
      email: "not-an-email",
      password: "password123",
    });
    expect(parsed.success).toBe(false);
  });

  it("requires a password", () => {
    const parsed = loginSchema.safeParse({
      email: "ada@example.com",
      password: "",
    });
    expect(parsed.success).toBe(false);
    if (!parsed.success) {
      expect(parsed.error.issues[0]?.message).toBe("Password is required");
    }
  });
});

describe("registerSchema", () => {
  const valid = {
    username: "Ada Lovelace",
    email: "ada@example.com",
    password: "password123",
    confirmPassword: "password123",
  };

  it("accepts matching passwords", () => {
    expect(registerSchema.safeParse(valid).success).toBe(true);
  });

  it("rejects a short password", () => {
    const parsed = registerSchema.safeParse({
      ...valid,
      password: "short",
      confirmPassword: "short",
    });
    expect(parsed.success).toBe(false);
  });

  it("rejects mismatched passwords on the confirmation field", () => {
    const parsed = registerSchema.safeParse({
      ...valid,
      confirmPassword: "different",
    });
    expect(parsed.success).toBe(false);
    if (!parsed.success) {
      const issue = parsed.error.issues.find(
        (item) => item.path[0] === "confirmPassword",
      );
      expect(issue?.message).toBe("Passwords do not match");
    }
  });

  it("trims the username", () => {
    const parsed = registerSchema.parse({
      ...valid,
      username: "  Ada  ",
    });
    expect(parsed.username).toBe("Ada");
  });
});
