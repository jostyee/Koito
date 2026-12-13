import { useEffect, useState } from "react";
import { Modal } from "./Modal";
import { AsyncButton } from "../AsyncButton";
import { submitListen } from "api/api";
import { useNavigate } from "react-router";
import SubHeader from "../primitives/SubHeader";
import { useAppContext } from "~/providers/AppProvider";
import { formatDateForDatetimeLocal, parseDatetimeLocal } from "~/tz";

interface Props {
  open: boolean;
  setOpen: Function;
  trackid: number;
}

export default function AddListenModal({ open, setOpen, trackid }: Props) {
  const { forceTz } = useAppContext();
  const [ts, setTS] = useState<Date>(new Date());
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const navigate = useNavigate();

  useEffect(() => {
    if (open) {
      setTS(new Date());
      setError("");
    }
  }, [open]);

  const close = () => {
    setOpen(false);
  };

  const submit = () => {
    setLoading(true);
    submitListen(trackid.toString(), ts).then((r) => {
      if (r.ok) {
        setLoading(false);
        navigate(0);
      } else {
        r.json().then((r) => setError(r.error));
        setLoading(false);
      }
    });
  };

  return (
    <Modal isOpen={open} onClose={close}>
      <SubHeader>Add Listen</SubHeader>
      <div className="flex flex-col items-center gap-4">
        <input
          type="datetime-local"
          className="w-full mx-auto fg bg rounded p-2"
          value={formatDateForDatetimeLocal(ts, forceTz)}
          onChange={(e) => {
            const parsed = parseDatetimeLocal(e.target.value, forceTz);
            if (parsed) {
              setTS(parsed);
            }
          }}
        />
        <AsyncButton loading={loading} onClick={submit}>
          Submit
        </AsyncButton>
        <p className="error">{error}</p>
      </div>
    </Modal>
  );
}
