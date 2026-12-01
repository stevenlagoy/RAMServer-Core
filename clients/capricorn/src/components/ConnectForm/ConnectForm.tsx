import { useState, type FormEvent } from "react";
import { hostedServer } from "../../network/connection";
import styles from "./ConnectForm.module.scss";

const localServer = "127.0.0.1:8080";

type Props = {
    connecting: boolean;
    onConnect: (displayName: string, address: string) => void;
};

export default function ConnectForm({ connecting, onConnect }: Props) {
    const [displayName, setDisplayName] = useState("");
    const [serverAddress, setServerAddress] = useState(hostedServer);

    function submit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (displayName.trim() && serverAddress.trim()) {
            onConnect(displayName.trim(), serverAddress.trim());
        }
    }

    function selectServer(address: string) {
        setServerAddress(address);
    }

    return (
        <form className={styles.form} onSubmit={submit}>
            <label htmlFor="display-name">Your name</label>
            <input
                id="display-name"
                maxLength={32}
                placeholder="Display name"
                autoComplete="nickname"
                value={displayName}
                onChange={(event) => setDisplayName(event.target.value)}
                required
            />
            <label htmlFor="server-address">Server address</label>
            <div className={styles.presets} aria-label="Server presets">
                <button
                    type="button"
                    className={serverAddress === hostedServer ? styles.activePreset : styles.preset}
                    aria-pressed={serverAddress === hostedServer}
                    onClick={() => selectServer(hostedServer)}
                >
                    Hosted
                </button>
                <button
                    type="button"
                    className={serverAddress === localServer ? styles.activePreset : styles.preset}
                    aria-pressed={serverAddress === localServer}
                    onClick={() => selectServer(localServer)}
                >
                    Local WebSocket
                </button>
            </div>
            <input
                id="server-address"
                placeholder="localhost:8080 or another host:port"
                value={serverAddress}
                onChange={(event) => setServerAddress(event.target.value)}
                required
            />
            <button type="submit" disabled={connecting}>
                {connecting ? "Connecting..." : "Connect"}
            </button>
        </form>
    );
}