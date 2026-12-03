import { Button } from "@/components/ui/button";
import { Link, useNavigate } from "react-router";
import { useThemeStore } from "@/store/themeStore";
import { LogOut, Moon, Sun } from "lucide-react";
import { useAuth, useLogout } from "@/features/auth";

const Header = () => {
  const { theme, toggleTheme } = useThemeStore();
  const { user } = useAuth();
  const logout = useLogout();
  const navigate = useNavigate();

  const handleLogout = async () => {
    await logout.mutateAsync().catch(() => undefined);
    navigate("/login", { replace: true });
  };

  return (
    <header className="grid grid-cols-[2fr_1fr] items-center gap-2 px-4 py-2">
      <nav className="flex flex-wrap items-center gap-2 justify-around">
        <Button variant="outline" className="px-0">
          <Link to="/">Registry</Link>
        </Button>
        <Button variant="outline" className="px-0">
          <Link to="/products">Products</Link>
        </Button>
        <Button variant="outline" className="px-0">
          <Link to="/ingredients">Ingredients</Link>
        </Button>
        <Button variant="outline" className="px-0">
          <Link to="/recipes">Recipes</Link>
        </Button>
        <Button variant="outline" className="px-0">
          <Link to="/inventory">Inventory</Link>
        </Button>
        <Button variant="outline" className="px-0">
          <Link to="/sales">Sales</Link>
        </Button>
      </nav>

      <div className="flex items-center gap-2 justify-end">
        {user && (
          <span className="hidden max-w-48 truncate text-sm text-muted-foreground sm:inline">
            {user.username}
          </span>
        )}
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={handleLogout}
          disabled={logout.isPending}
        >
          <LogOut aria-hidden="true" />
          <span className="hidden sm:inline">
            {logout.isPending ? "Signing out..." : "Logout"}
          </span>
        </Button>
        <Button
          variant="outline"
          size="icon"
          onClick={toggleTheme}
          aria-label={
            theme === "dark" ? "Switch to light mode" : "Switch to dark mode"
          }
        >
          {theme === "dark" ? (
            <Sun className="h-4 w-4" />
          ) : (
            <Moon className="h-4 w-4" />
          )}
        </Button>
      </div>
    </header>
  );
};

export default Header;
