import { describe, expect, it } from "vitest";
import { validateTarget } from "@/components/px/target-form";

describe("validateTarget", () => {
  it.each(["example.com", "https://example.com/path", "lab:h3", "  www.example.org  "])("accepts %s", (v) => {
    expect(validateTarget(v)).toBeNull();
  });
  it.each(["", "http://example.com", "ftp://example.com", "localhost", "https://user:pw@example.com", "lab:h4"])(
    "rejects %s",
    (v) => {
      expect(validateTarget(v)).not.toBeNull();
    },
  );
});
