import { Button } from "@/components/ui/button";
import { Link } from "react-router";
import { useThemeStore } from "@/store/themeStore";
import { Moon, Sun } from "lucide-react";

const Header = () => {
  const { theme, toggleTheme } = useThemeStore();
  return (
    <header className="flex justify-around py-2 px-4">
      <Button variant="outline" className="px-0">
        <Link to="/">Registry</Link>
      </Button>
      <Button variant="outline" className="px-0">
        <Link to="/products">Products</Link>
      </Button>
      <Button variant="outline" className="px-0">
        <Link to="/sales">Sales</Link>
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
    </header>
  );
};

export default Header;
