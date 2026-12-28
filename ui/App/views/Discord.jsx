import React, {useEffect, useState} from "react";
import {Link, useParams} from "react-router";
import {useTranslation} from "react-i18next";
import discordResource from "../../api/resources/discord";
import ServerScopeHeader from "../components/ServerScopeHeader";
import Panel from "../components/Panel";
import Input from "../components/Input";
import Label from "../components/Label";
import Button from "../components/Button";

const modOptions = ["deaths", "research", "rockets", "mod_events"];

const Discord = () => {
    const {t} = useTranslation();
    const {serverId} = useParams();
    const [saved, setSaved] = useState(null);
    const [settings, setSettings] = useState(null);
    const [status, setStatus] = useState(null);
    const [mod, setMod] = useState(null);
    const [isSaving, setIsSaving] = useState(false);
    const [isTesting, setIsTesting] = useState(false);

    const show = res => {
        setSaved(res.settings);
        setSettings(res.settings);
        setStatus(res.status);
        setMod(res.mod);
    };

    useEffect(() => {
        let mounted = true;
        setSettings(null);
        // the client shows the errors
        discordResource.get(serverId).then(res => mounted && show(res)).catch(() => undefined);
        return () => {
            mounted = false;
        };
    }, [serverId]);

    const save = async event => {
        event.preventDefault();
        setIsSaving(true);
        try {
            show(await discordResource.update(serverId, settings));
            window.flash(t("saved"), "green");
        } catch (err) {
            // shown by the client
        } finally {
            setIsSaving(false);
        }
    };

    const test = async () => {
        setIsTesting(true);
        try {
            await discordResource.test(serverId);
            window.flash(t("discord.test_sent"), "green");
        } catch (err) {
            // shown by the client
        } finally {
            setIsTesting(false);
        }
        discordResource.get(serverId).then(res => setStatus(res.status)).catch(() => undefined);
    };

    const option = (key, label) => (
        <label className="block text-gray-500 font-bold mb-1">
            <input
                className="mr-2 leading-tight"
                type="checkbox"
                name={key}
                checked={settings[key]}
                onChange={event => setSettings({...settings, [key]: event.target.checked})}
            />
            <span className="text-sm">{label}</span>
        </label>
    );

    const modWarning = settings && mod !== "enabled" && modOptions.some(key => settings[key]);
    const isDirty = JSON.stringify(settings) !== JSON.stringify(saved);

    return (
        <>
            <ServerScopeHeader/>
            {settings && <form className="mb-4" onSubmit={save}>
                <Panel
                    title={t("discord.title")}
                    content={
                        <>
                            {!status.configured && <p className="mb-4 text-orange font-bold">{t("discord.no_token")}</p>}
                            {status.error && <p className="mb-4 text-red font-bold">{t("discord.error", {error: status.error})}</p>}
                            {status.listening && <p className="mb-4 text-green font-bold">{t("discord.listening")}</p>}
                            <div className="mb-6">
                                <Label htmlFor="channel_id" text={t("discord.channel_id")}/>
                                <Input
                                    name="channel_id"
                                    value={settings.channel_id}
                                    hasAutoComplete={false}
                                    onChange={event => setSettings({...settings, channel_id: event.target.value})}
                                />
                                <p className="text-sm italic">{t("discord.channel_hint")}</p>
                            </div>
                            <div className="grid md:grid-cols-2 gap-6">
                                <div>
                                    <Label text={t("discord.show")}/>
                                    {option("joins", t("discord.joins"))}
                                    {option("chat_to_discord", t("discord.chat_to_discord"))}
                                    {option("server_status", t("discord.server_status"))}
                                    <p className="text-sm italic mt-4 mb-1">{t("discord.needs_mod")}</p>
                                    {option("deaths", t("discord.deaths"))}
                                    {option("research", t("discord.research"))}
                                    {option("rockets", t("discord.rockets"))}
                                    {option("mod_events", t("discord.mod_events"))}
                                    {modWarning && <p className="mt-2 text-orange font-bold" role="alert">
                                        {mod === "disabled" ? t("discord.mod_disabled") : t("discord.mod_missing")}
                                        {" "}
                                        <Link className="underline" to={`/servers/${serverId}/mods`}>{t("discord.open_mods")}</Link>
                                    </p>}
                                </div>
                                <div>
                                    <Label text={t("discord.to_game")}/>
                                    {option("chat_to_game", t("discord.chat_to_game"))}
                                    <p className="text-sm italic">{t("discord.chat_to_game_hint")}</p>
                                </div>
                            </div>
                        </>
                    }
                    actions={
                        <>
                            <Button isSubmit={true} type="success" className="mr-2" isLoading={isSaving} isDisabled={!isDirty}>
                                {t("save")}
                            </Button>
                            <Button
                                onClick={test}
                                isLoading={isTesting}
                                isDisabled={isDirty || !status.configured || !settings.channel_id}
                            >
                                {t("discord.test")}
                            </Button>
                        </>
                    }
                />
            </form>}
        </>
    );
};

export default Discord;
