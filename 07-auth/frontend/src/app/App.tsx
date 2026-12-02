import Header from "@/components/Header";
import "./App.css";
import { Outlet } from "react-router";
import { Suspense } from "react";

function App() {
  return (
    <>
      <Header />
      <Suspense fallback={<div className="p-6">Loading Page...</div>}>
        <Outlet />
      </Suspense>
    </>
  );
}

export default App;
