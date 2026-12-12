import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { CalendarDayCell as DayCellData } from "@/components/ActivityCalendar/types";
import { CalendarDayCell } from "@/components/MemoContent/calendar/CalendarDayCell";
import type { CalendarItem } from "@/components/MemoContent/calendar/parseCalendarBlock";

const day: DayCellData = { date: "2026-12-12", label: "12", count: 1, isCurrentMonth: true, isToday: false, isSelected: false };

const taskDot = (items: CalendarItem[]) => {
  const { container } = render(<CalendarDayCell day={day} items={items} dayEvents={[]} events={[]} showTaskDot />);
  return container.querySelector("span.h-1\\.5.w-1\\.5");
};

describe("calendar day cell task dot", () => {
  it("is red when one or more of the day's todos is marked important", () => {
    expect(taskDot([{ text: "a", marker: " ", important: true }])).toHaveClass("bg-red-500");
    expect(taskDot([{ text: "a", marker: " " }, { text: "b", marker: "x", important: true }])).toHaveClass("bg-red-500");
  });

  it("stays the usual color when none is important", () => {
    expect(taskDot([{ text: "a", marker: " " }])).toHaveClass("bg-primary/70");
  });
});
